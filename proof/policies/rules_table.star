FACTS = {
    "organization": {"type": "text", "required": True},
    "role": {"type": "text", "required": True},
}
RULES = {
{{.Rules}}}

def evaluate(input, data):
    rule = RULES.get(input.caller)
    return rule != None and rule[0] == input.facts["organization"] and rule[1] == input.facts["role"]
