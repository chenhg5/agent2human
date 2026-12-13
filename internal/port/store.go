// Package port declares the interfaces between a2h's core and the outside
// world. Implementations live in internal/adapter/<kind>/<name>; the core
// (internal/app, internal/cli) only sees these interfaces. port imports
// nothing from a2h except domain.
package port

import (
	"context"

	"github.com/chenhg5/agent2human/internal/domain"
)

// Migration identifies one schema migration of a store.
type Migration struct {
	Version int    `json:"version"`
	Name    string `json:"name"`
}

// StoreFactory opens stores and describes their schema. cmd/a2h picks the
// implementation; everything else uses this interface.
type StoreFactory interface {
	// Open opens (creating if needed) the store at path.
	Open(path string) (Store, error)
	// Migrations lists the schema migrations a fully migrated store has, in order.
	Migrations() []Migration
}

// Store persists a2h's policy and metadata.
type Store interface {
	Close() error

	// Migrate applies pending migrations and returns the ones applied.
	Migrate(ctx context.Context) ([]Migration, error)
	// LockUpgrade serializes migrations and one-time upgrades between
	// processes opening the same store: it waits for another holder and
	// keeps the lock until unlock is called.
	LockUpgrade(ctx context.Context) (unlock func(), err error)
	// SchemaVersion is the highest applied migration (0 for a new store).
	SchemaVersion(ctx context.Context) (int, error)
	// SnapshotTo writes a consistent copy of the whole store to a new file
	// at path, while it stays in use (backups).
	SnapshotTo(ctx context.Context, path string) error
	// IntegrityCheck reports a damaged store as an error.
	IntegrityCheck(ctx context.Context) error
	// Counts returns how many records of each kind the store holds:
	// contacts, groups, rules, formats, voice_examples, voice_corrections,
	// messages, checks, approvals, policy_versions.
	Counts(ctx context.Context) (map[string]int, error)

	SetMeta(ctx context.Context, key, value string) error
	Meta(ctx context.Context, key string) (value string, ok bool, err error)

	// LoadPolicy returns the whole stored policy, lists sorted by id.
	LoadPolicy(ctx context.Context) (*domain.Policy, error)
	// SavePolicy replaces the stored policy with p atomically. When
	// rec.Changes is non-nil it also records a policy version (and
	// rec.Event, if set, tied to that version) in the same transaction and
	// returns the version.
	SavePolicy(ctx context.Context, p *domain.Policy, rec PolicyRecord) (*domain.PolicyVersion, error)
	// LatestPolicyVersion returns the newest policy version, or nil.
	LatestPolicyVersion(ctx context.Context) (*domain.PolicyVersion, error)
	// GetPolicyVersion returns the policy version with this id (pv_0001), or nil.
	GetPolicyVersion(ctx context.Context, id string) (*domain.PolicyVersion, error)
	// MergeEvents returns recorded merge/link/unlink events, oldest first.
	MergeEvents(ctx context.Context) ([]domain.MergeEvent, error)
	// ContactByAccount returns the id of the contact that has an account
	// whose identifier field matches ref (normalized), or "" if none.
	ContactByAccount(ctx context.Context, ref domain.AccountRef) (string, error)

	// SaveCheck records a draft check, filling in ID and CreatedAt.
	SaveCheck(ctx context.Context, c *domain.CheckRecord) error
	// GetCheck returns the check with this id (ck_0001), or nil.
	GetCheck(ctx context.Context, id string) (*domain.CheckRecord, error)
	// SaveJudgment records how a check's semantic items were judged and
	// the verdict that follows.
	SaveJudgment(ctx context.Context, id, verdict, judgedBy string, items []domain.JudgeRecord, review ...*domain.CheckRecord) error
	// JudgeCache returns who judged and the answers saved under key (a
	// hash of judge, draft, questions and policy version), or nil.
	JudgeCache(ctx context.Context, key string) (string, []domain.JudgeRecord, error)
	// SaveApproval stores a pending approval for a.CheckID and returns it
	// with ID and CreatedAt; a check that has one returns the existing one.
	SaveApproval(ctx context.Context, a *domain.Approval) (*domain.Approval, error)
	// GetApproval returns the approval with this id (ap_0001), or nil.
	GetApproval(ctx context.Context, id string) (*domain.Approval, error)
	// ApprovalForCheck returns the approval a check was requested for or
	// produced (the check of an edited text), or nil.
	ApprovalForCheck(ctx context.Context, checkID string) (*domain.Approval, error)
	// ListApprovals returns approvals with status ("" for all), newest first.
	LoadReview(ctx context.Context, full bool) (domain.ReviewState, error)
	CommitReview(ctx context.Context, approval *domain.Approval, corrections []domain.VoiceCorrection, mutate func(*domain.ReviewState) error) (bool, error)
	ListApprovals(ctx context.Context, status string) ([]domain.Approval, error)
	// DecideApproval stores a decision on a pending approval (status,
	// decided_by, decided_at, reason, final_text, final_check_id); false
	// when it is no longer pending.
	DecideApproval(ctx context.Context, a *domain.Approval) (bool, error)
	// ListPolicyVersions returns the policy versions made at or after since
	// (RFC 3339; "" for all), newest first, at most limit (0: all).
	ListPolicyVersions(ctx context.Context, since string, limit int) ([]domain.PolicyVersion, error)
	// SaveJudgeCache keeps a judge's answers under key.
	SaveJudgeCache(ctx context.Context, key, judgedBy string, items []domain.JudgeRecord, review ...*domain.CheckRecord) error
	// AddMessage records a message log entry, filling in ID and CreatedAt.
	AddMessage(ctx context.Context, m *domain.MessageRecord) error
	// GetMessage returns the entry with this id (ml_0001), or nil.
	GetMessage(ctx context.Context, id string) (*domain.MessageRecord, error)
	// ListMessages returns the entries matching f, newest first.
	ListMessages(ctx context.Context, f domain.MessageFilter) ([]domain.MessageRecord, error)
	// PruneMessages deletes entries created before `before` (RFC 3339) and
	// the unreferenced checks from before then; it returns how many entries.
	PruneMessages(ctx context.Context, before string) (int, error)
	ListMemoryKinds(ctx context.Context) ([]domain.MemoryKind, error)
	GetMemoryKind(ctx context.Context, name string) (*domain.MemoryKind, error)
	SaveMemoryKind(ctx context.Context, kind domain.MemoryKind) error
	DeleteMemoryKind(ctx context.Context, name string) (bool, error)
	AddMemory(ctx context.Context, m *domain.Memory) error
	ApplyMemoryProposal(ctx context.Context, kind *domain.MemoryKind, items, resolved []domain.Memory, source *domain.MessageRecord, needsReply *bool) (bool, error)
	SaveMemory(ctx context.Context, m *domain.Memory) error
	GetMemory(ctx context.Context, id string) (*domain.Memory, error)
	ListMemories(ctx context.Context, f domain.MemoryFilter) ([]domain.Memory, error)
	DeleteMemory(ctx context.Context, id string) (bool, error)
	GetOutcome(ctx context.Context, messageID string) (*domain.Outcome, error)
	SaveOutcome(ctx context.Context, o *domain.Outcome) error
	ListOutcomes(ctx context.Context) ([]domain.Outcome, error)
	RelationshipSetting(ctx context.Context, key string) (string, error)
	SetRelationshipSetting(ctx context.Context, key, value string) error
	// SaveBriefSnapshot keeps a resolved brief (JSON) under its etag; saving
	// an etag that exists changes nothing.
	SaveBriefSnapshot(ctx context.Context, etag string, brief []byte) error
	// BriefSnapshot returns the brief saved under etag, or nil.
	BriefSnapshot(ctx context.Context, etag string) ([]byte, error)
	// SaveSetup replaces the current setup session and its candidates.
	SaveSetup(ctx context.Context, s *domain.SetupSession, cands []domain.SetupCandidate) error
	// LoadSetup returns the current setup session and its candidates (nil
	// when there is none).
	LoadSetup(ctx context.Context) (*domain.SetupSession, []domain.SetupCandidate, error)
	// ResetSetup deletes every setup session and candidate.
	ResetSetup(ctx context.Context) error
	// SaveGuessMarks replaces the marks of the contacts and groups given;
	// a mark with no fields deletes it.
	SaveGuessMarks(ctx context.Context, marks []domain.GuessMark) error
	// GuessMarks returns every mark.
	GuessMarks(ctx context.Context) ([]domain.GuessMark, error)
	// SaveStyleObserved stores style statistics for scope ("" overall, or
	// a contact id); nil deletes them.
	SaveStyleObserved(ctx context.Context, scope string, s *domain.UserStyle, at string) error
	// StyleObserved returns the statistics for scope, or nil.
	StyleObserved(ctx context.Context, scope string) (*domain.UserStyle, error)
	// AddStyleExample stores an example sentence and returns it with its
	// new id (se_NNNN).
	AddStyleExample(ctx context.Context, e domain.StyleExample) (*domain.StyleExample, error)
	// RemoveStyleExample deletes one; false when there is no such id.
	RemoveStyleExample(ctx context.Context, id string) (bool, error)
	// StyleExamples lists every example, oldest first.
	StyleExamples(ctx context.Context) ([]domain.StyleExample, error)

	// AddVoiceCorrection stores a correction and returns it with its id
	// (vc_0001). It keeps at most domain.MaxVoicePerTarget per contact or
	// group, deleting the oldest.
	AddVoiceCorrection(ctx context.Context, v domain.VoiceCorrection) (*domain.VoiceCorrection, error)
	// ListVoiceCorrections lists the corrections a filter selects, newest
	// first.
	ListVoiceCorrections(ctx context.Context, f domain.VoiceFilter) ([]domain.VoiceCorrection, error)
	// UpdateVoiceCorrection sets a correction's kind and reason; nil when
	// there is no such id.
	UpdateVoiceCorrection(ctx context.Context, id, kind, reason string) (*domain.VoiceCorrection, error)
	// RefreshVoiceCorrection updates an existing correction with a repeat of
	// it: reason, note, kind, via, said and created_at from v; nil when
	// there is no such id.
	RefreshVoiceCorrection(ctx context.Context, id string, v domain.VoiceCorrection) (*domain.VoiceCorrection, error)
	// DeleteVoiceCorrections deletes what a filter selects (Kind and Limit
	// are ignored) and returns how many.
	DeleteVoiceCorrections(ctx context.Context, f domain.VoiceFilter) (int, error)
}

// PolicyRecord describes a policy change for SavePolicy.
type PolicyRecord struct {
	Hash            string             // snapshot hash of the new policy
	Source          string             // who changed it: "init:default", "apply:<file>", "cli:contact merge"
	Changes         any                // the diff; nil records no version
	Event           *domain.MergeEvent // optional; its ID, Seq and PolicyVersion are filled in
	Via             string             // where the change was made: cli, web, chat
	Said            string             // the user's words, when they agreed in a conversation
	Consent         string             // what the user confirmed, for a change that needed it
	domain.Decision                    // what the change did (action, rule, scope, pack)
}
