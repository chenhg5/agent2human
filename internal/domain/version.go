package domain

import "fmt"

// PolicyVersion is one recorded change of the stored policy.
type PolicyVersion struct {
	Seq          int64  `json:"-"`
	ID           string `json:"id"` // pv_0001
	CreatedAt    string `json:"created_at"`
	SnapshotHash string `json:"snapshot_hash"`
	Source       string `json:"source"`
}

// PolicyVersionID formats a policy version sequence number as pv_0001.
func PolicyVersionID(seq int64) string { return fmt.Sprintf("pv_%04d", seq) }
