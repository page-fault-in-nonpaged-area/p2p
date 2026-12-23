FACTS = {
    "organization": {"type": "text", "required": True},
    "role": {"type": "text", "required": True},
}
RULES = [
{{.Rules}}]

def evaluate(input, data):
    organization = input.facts["organization"]
    role = input.facts["role"]
    for rule_caller, rule_organization, rule_role in RULES:
        if rule_caller == input.caller and rule_organization == organization and rule_role == role:
            return True
    return False
