package domain

// Message is user-facing text that is not yet rendered: a catalog key and
// its arguments. internal/i18n renders it in the brief's language, so
// domain and checkers never hard-code a language.
type Message struct {
	Key  string `json:"key"`
	Args []any  `json:"args,omitempty"`
}

// Msg builds a Message.
func Msg(key string, args ...any) Message { return Message{Key: key, Args: args} }

// IsZero reports whether no message is set.
func (m Message) IsZero() bool { return m.Key == "" }

// MessageList is a list of messages rendered as one comma-separated list
// in the target language (e.g. kinds of credentials found).
type MessageList []Message
