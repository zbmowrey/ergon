package domain

// CheckOwnerWords is the write-once rule of owner_words (02#4.2, P-01 criterion 3): an agent may
// set the owner's words while the task has none; once set, only the owner changes or clears them,
// itself or through relay on_behalf_of (A-3). Sending the stored words again is no change and is
// not refused. byOwner says the call speaks for the owner.
func CheckOwnerWords(stored *Task, in Input, byOwner bool) error {
	v, given := in[fieldOwnerWords]
	if !given || byOwner || stored.OwnerWords == nil {
		return nil
	}
	if s, ok := v.(string); ok && s == *stored.OwnerWords {
		return nil
	}
	return &RefusalError{
		Code: CodeFieldNotWritable, Detail: "owner_words is write-once for agents: once set, only the owner changes it",
		Fields: []FieldProblem{{
			Field: fieldOwnerWords, Code: FieldNotWritable,
			Problem: "is write-once for agents; the owner changes it, and adds to it with a comment on the owner's behalf",
		}},
	}
}

const fieldOwnerWords = "owner_words"
