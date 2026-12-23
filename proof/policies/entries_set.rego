package locks.lock_modifyevent

default allow := false

allow if {
{{.First}}	input.event_project == input.project
	some role in ["owner", "editor"]
	data.roles[input.organization][input.project][input.caller][role]
{{.Last}}}
