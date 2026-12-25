package contract

// The rows and the pages on the wire (04#2, 04#7, 05#6), as transport writes them.

func number() *Schema  { return &Schema{Type: "number"} }
func anyJSON() *Schema { return &Schema{} }

// req is a member that is always present; maybe one that a REST answer sends as null and an MCP
// answer leaves out (API-01, MCP-08).
func req(name string, s *Schema) member   { return member{name: name, schema: s, required: true} }
func maybe(name string, s *Schema) member { return member{name: name, schema: nullable(s)} }

// mapOf is an object whose members are all of one schema, keyed by name.
func mapOf(values *Schema) *Schema { return &Schema{Type: typeObject, AdditionalProperties: values} }

// oneOfWords is a string of the given values, for a closed set that is not one of 02#5's enums.
func oneOfWords(values ...string) *Schema {
	s := str()
	for _, v := range values {
		s.Enum = append(s.Enum, v)
	}
	return s
}

// TaskRef is what an MCP write returns of its task (05#6): enough to act on it next.
func TaskRef() *Schema {
	return object("The task's identity and where it stands.",
		req("id", id()), req("key", str()), req("status", enumOf("status")), req("version", integer()),
		req("last_event_seq", integer()))
}

// Event is an audit event on the wire (02#12).
func Event() *Schema {
	change := object("One field's change.", req("field", str()), req("before", anyJSON()), req("after", anyJSON()))
	return object("An audit event (domain model section 12).",
		req("seq", integer()), req("id", id()), req("occurred_at", when()), req("actor", id()),
		maybe("on_behalf_of", id()), maybe("session_ref", str()), maybe("worker_label", str()),
		req("surface", enumOf("surface")), req("action", str()), req("entity", enumOf("entity")),
		req("entity_id", id()), maybe("task_id", id()), maybe("attempt_id", id()), req("changes", listOf(change)),
		maybe("reason", str()), maybe("from_status", enumOf("status")), maybe("to_status", enumOf("status")),
		maybe("task_version", integer()), maybe("request_id", str()), maybe("idempotency_key", str()))
}

// Actor is an actor (02#3); it never carries a credential.
func Actor() *Schema {
	return object("An actor (domain model section 3).",
		req("id", id()), req("handle", str()), req("display_name", str()), req("kind", enumOf("actor_kind")),
		maybe("agent_kind", str()), req("capabilities", listOf(enumOf("capability"))), req("is_owner", boolean()),
		req("created_at", when()), maybe("disabled_at", when()), maybe("last_seen_at", when()),
		maybe("held_at", when()), maybe("held_by", id()), maybe("held_reason", str()))
}

// Lane is a lane (02#6).
func Lane() *Schema {
	return object("A lane (domain model section 6).",
		req("key", str()), req("name", str()), maybe("description", str()), req("accepts_from", listOf(str())),
		req("guarded", boolean()), maybe("lease_seconds", integer()), req("position", integer()), maybe("archived_at", when()))
}

// Attachment is an attachment (02#9) without its storage key. The members of a file, a comment, an
// attempt and a removal are null until their operations exist.
func Attachment() *Schema {
	return object("An attachment (domain model section 9); never its storage key.",
		req("id", id()), req("task_id", id()), maybe("comment_id", id()), maybe("attempt_id", id()),
		req("kind", enumOf("attachment_kind")), req("role", enumOf("attachment_role")), maybe("title", str()),
		maybe("description", str()), maybe("url", str()), maybe("repo", str()), maybe("path", str()), maybe("ref", str()),
		maybe("locator", str()), maybe("external_system", str()), maybe("external_id", str()), maybe("file_name", str()),
		maybe("media_type", str()), maybe("size_bytes", integer()), maybe("sha256", str()), req("added_by", id()),
		req("created_at", when()), maybe("removed_at", when()), maybe("removed_by", id()))
}

// Comment is a comment (02#8). attempt_id and edited_at are null until attempts and comment.edit.
func Comment() *Schema {
	return object("A comment (domain model section 8).",
		req("id", id()), req("task_id", id()), maybe("attempt_id", id()), req("author", id()), maybe("on_behalf_of", id()),
		req("kind", enumOf("comment_kind")), req("body", str()), maybe("reply_to", id()), req("created_at", when()),
		maybe("edited_at", when()), req("version", integer()))
}

// Tag is a tag (02#6); a read adds uses, how many tasks hold it.
func Tag() *Schema {
	return object("A tag (domain model section 6).",
		req("name", str()), maybe("description", str()), maybe("color", str()), req("created_at", when()),
		opt("uses", described(integer(), "How many tasks hold the tag; on reads.")))
}

// Credential is a token's row (04#3.1) without its secret's hash; issue adds the secret, once.
func Credential() *Schema {
	return object("A credential (04-api.md section 3.1); never its hash.",
		req("id", id()), req("actor", id()), req("name", str()), req("scopes", listOf(enumOf("capability"))),
		req("prefix", str()), req("created_at", when()), req("created_by", id()), req("expires_at", when()),
		maybe("last_used_at", when()), maybe("revoked_at", when()), maybe("revoked_by", id()), maybe("revoke_reason", str()),
		opt("secret", described(str(), "The token itself: only in credential.issue's answer, once.")))
}

// View is a saved view (07-dashboard-views.md section 8), with whether it is built in and hidden.
func View() *Schema {
	return object("A saved view (dashboard views section 8): a page's address under a name.",
		req("id", id()), req("slug", described(str(), "The view's address word: /views/<slug>.")), req("name", str()),
		req("kind", oneOfWords("list", "board", "flow", "waiting", "workers")),
		req("query", described(str(), "The query string of the page's address, without ?, exactly as saved.")),
		req("is_default", boolean()), req("position", integer()), req("builtin", boolean()), req("hidden", boolean()),
		req("created_at", when()), req("updated_at", when()), req("version", integer()))
}

// Me is actor.me's answer (04#3.3): the actor, the credential the call came with and the
// capabilities in effect.
func Me() *Schema {
	cred := object("The credential of this call.",
		req("id", id()), req("name", str()), req("scopes", listOf(enumOf("capability"))), req("expires_at", when()))
	return object("Who the caller is and what it may do.",
		req("actor", Actor()), maybe("credential", cred), req("effective_capabilities", listOf(enumOf("capability"))))
}

// Setting is a setting with its value now (02#18): updated_at is null at the default.
func Setting() *Schema {
	return object("A setting and its value.",
		req("key", str()), req("kind", str()), req("value", anyJSON()), req("default", anyJSON()), req("min", number()),
		maybe("max", number()), req("values", listOf(str())), req("doc", str()), maybe("updated_at", when()))
}

// metaParts is meta.describe's content, by part (02#16.3, 05#8).
func metaParts() []member {
	field := object("A field of the task and its rules.",
		req("section", str()), req("kind", str()), maybe("of", str()), req("null", str()), req("writers", listOf(str())),
		maybe("min", integer()), maybe("max", integer()), req("default", anyJSON()))
	limit := object("A limit.", req("value", integer()), req("unit", str()), req("rule", str()))
	rule := object("A row of the transition table (02#13.3).",
		req("id", str()), req("operation", str()), req("from", listOf(enumOf("status"))), req("to", listOf(enumOf("status"))),
		req("who", listOf(enumOf("capability"))), req("force", boolean()))
	return []member{
		req("enums", mapOf(listOf(str()))), req("fields", mapOf(field)), req("limits", mapOf(limit)),
		req("settings", listOf(Setting())), req("rules", listOf(rule)),
	}
}

// Meta is meta.describe's answer on REST: every part at once.
func Meta() *Schema {
	return object("What is valid: the enums, the task's fields with their rules, every limit and every setting.",
		append([]member{req("api_version", str())}, metaParts()...)...)
}

// MetaPart is meta_describe's answer on MCP: the index of the parts and their sizes, or one part.
func MetaPart() *Schema {
	index := listOf(object("A part and its size.", req("part", str()), req("bytes", integer())))
	members := []member{req("api_version", str()), opt("parts", index)}
	for _, m := range metaParts() {
		members = append(members, opt(m.name, m.schema))
	}
	tool := object("A tool: its operation, whether it reads or writes, and the capability it needs.",
		req("name", str()), req("operation", str()), req("kind", oneOfWords("read", "write")), req("needs", enumOf("capability")), opt("also", described(enumOf("capability"), "A second capability that lets the call through; the operation decides by the row.")),
		req("description", str()))
	members = append(members, opt("tools", listOf(tool)))
	return object("The index of meta.describe's parts, or the one part asked for.", members...)
}

// Items is a list's answer (04#7): its rows, and next_cursor, set when a later page has more.
func Items(row *Schema) *Schema {
	return object("A list or a page of it.", req("items", listOf(row)), maybe("next_cursor", str()))
}

// EventPage is a page of events in seq order (04#7.5): event.list adds high_water_seq.
func EventPage() *Schema {
	page := Items(Event())
	page.Properties["high_water_seq"] = described(integer(), "The last seq committed; on event.list.")
	page.PropertyOrder = append(page.PropertyOrder, "high_water_seq")
	return page
}

// Problem is the RFC 9457 problem document every REST refusal answers (04#10); a code's own
// members (capability, entity, limit, ...) are added beside these.
func Problem() *Schema {
	field := object("A field that failed, with its code.", req("field", str()), req("code", str()), req("message", str()),
		opt("max", integer()))
	return object("An RFC 9457 problem document (04-api.md section 10), with the members its code carries.",
		req("type", str()), req("title", str()), req("status", integer()), opt("detail", str()), opt("instance", str()),
		req("code", str()), req("request_id", str()), opt("errors", listOf(field)),
		maybe("capability", enumOf("capability")), maybe("entity", enumOf("entity")), opt("current_version", integer()),
		opt("changed_fields", listOf(str())), opt("allowed_operations", listOf(str())), opt("missing", listOf(str())),
		opt("limit", str()), opt("max", integer()), opt("retry_after_seconds", integer()),
		opt("closest", described(listOf(str()), "A task key not found: the keys of the live tasks nearest it (P-20).")))
}

// ToolError is a refusal or failure as an MCP tool's result with isError (MCP-09, 05#13).
func ToolError() *Schema {
	return object("A tool error.", req("code", str()), req("message", str()), req("retryable", boolean()),
		opt("details", &Schema{Type: typeObject}))
}
