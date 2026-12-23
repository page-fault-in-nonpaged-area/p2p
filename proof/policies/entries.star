FACTS = {
    "organization": {"type": "text", "required": True},
    "project": {"type": "text", "required": True},
    "event_project": {"type": "text", "required": True},
}
DATA = ["roles"]
MAY_MODIFY = {"owner": True, "editor": True}

def evaluate(input, data):
    project = input.facts["project"]
    if input.facts["event_project"] != project:
        return False
    for role in data["roles"].get((input.facts["organization"], project, input.caller), []):
        if role in MAY_MODIFY:
            return True
    return False
