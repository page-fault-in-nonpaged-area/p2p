package locks.lock_modifyevent

may_modify := {"owner", "editor"}

default allow := false

allow if {
{{.First}}	input.event_project == input.project
	some role in data.roles[concat("/", [input.organization, input.project, input.caller])]
	role in may_modify
{{.Last}}}
