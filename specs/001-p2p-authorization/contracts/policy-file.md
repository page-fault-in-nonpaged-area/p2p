# The policy file

This document fixes the form of a policy file, everything that a policy can use, and how p2p checks and runs it. It is the same for a policy of a team, a shared policy (FR-060), and a built-in policy (FR-061).

Words in this document:

| Word | Meaning |
|---|---|
| policy file | One (1) text in Starlark, usually with the name `policy.star`. The name has no meaning to p2p. |
| check | Everything that p2p does with a policy file before a question can reach it. It includes loading. |
| loading | The last part of the check. It compiles the file and runs its top level one (1) time. |
| decision | One (1) call of `evaluate`. |
| step | The unit of work. Starlark counts ten (10) steps for each call and for each jump back in a loop. |
| guard | A checked function that takes the place of an operator, a built-in function, or a method. It adds up the cost before it does the work. |
| fails | The policy stops. The app gets an error and never an output. |
| cause | The name of a reason why p2p refuses something, such as `policy_failed`. An answer does not contain it, because the state code alone says the cause. The record that a node writes about the refusal of a question or a load has it in the field `result`. Section 11 and `x-causes` in the API files give the state code of each cause. |

Numbers marked **(chosen)** are judgements. The code has them, and they hold like every other number, but nobody has measured whether another value is better. The settings `decision_time`, `decision_steps`, and `decision_memory` come from FR-011.

## 1. Form of the file

```python
FACTS = {"organization": {"type": "text", "required": True}}
DATA = ["roles"]

def evaluate(input, data):
    key = (input.facts["organization"], input.caller)
    return "billing-admin" in data["roles"].get(key, [])
```

| Part | Rule |
|---|---|
| `FACTS = {...}` | Required, exactly one (1) time. It declares the facts (FR-007). It can be `{}`. |
| `DATA = [...]` | Declares the data sets that the policy reads (FR-007). Leave it out if the policy reads none. `DATA = []` means the same. |
| `def evaluate(input, data):` | Required, exactly one (1) time, with exactly these two (2) parameter names, without defaults. p2p calls it for each question. |
| everything else | Constants and helper functions. Their names have only plain letters, as below. The order of all parts is free. |

Rules for the text of the file:

- It is UTF-8 without a byte order mark. Reason: a dump carries the file as JSON text, and every byte must survive (FR-035).
- It has no zero byte (NUL). Reason: the parser of starlark-go ends the file there, so a person would read code that never runs.
- It has none of the characters below, because they can hide code from a person. Reason: every app can use a shared policy, and reads its file first.
  - These are: every control character except the tab and the line end, a carriage return without a line feed directly after it, `U+2028`, `U+2029`, `U+202A` to `U+202E`, and `U+2066` to `U+2069`.
  - Example: a terminal writes over the text in front of a lone carriage return, but the parser ends a line there and runs what follows.
  - A text in the code can have each of them as an escape, for example `"\r"` or `"\u202e"`.
  - Inside a text or a comment, p2p allows letters that look like others, and characters that nobody can see, such as `U+200B` and `U+200D`, because authors write in many languages. Two (2) texts can therefore look the same and be different.
  - p2p allows letters that run from right to left, and the marks `U+200E`, `U+200F`, and `U+061C`. A view can then show the parts of a line in another order than p2p runs them, for example two (2) numbers between two (2) such texts.
- **Every name in the code has only the letters `a` to `z` and `A` to `Z`, the digits `0` to `9`, and `_` (chosen).** This is true for constants, functions, parameters, variables, named arguments, and names behind a dot. Reasons:
  - starlark-go allows every letter of Unicode in a name. At least six (6) of them show as nothing or as a blank, for example `U+3164`. A name that nobody sees can then stand behind `return caller == "alice" or`, and the policy says yes to everyone.
  - Some letters look like others. The Latin `a` and the Cyrillic `U+0430` make two (2) different names that look the same.
  - Which characters are letters depends on the version of Go. Without this rule, p2p-m and a node of another release can judge the same file differently.
- The lines of a file begin with tabs only, or with spaces only. Empty lines do not count, but comments, continued lines, and lines inside of a long text do. Reason: starlark-go counts a tab up to the next multiple of eight (8) columns, and many editors show it with four (4). A line can then seem to stand outside of an `if` that it belongs to.
- It has 1 to 262,144 bytes (256 KiB) **(chosen)**. The space of the owner limits it too (FR-030).
- It has a maximum of 100,000 parts **(chosen)**. A part is one (1) node that `syntax.Walk` of starlark-go visits. A name inside of nested functions counts one (1) part more for each function around it after the first. Reason: starlark-go keeps such a name for each of these functions.
- The parser of starlark-go limits how deep brackets and blocks are nested. It counts several levels for each bracket. About 75 brackets or 988 blocks inside each other are possible.
- p2p keeps every byte, also comments and line ends. It never formats a file.

The dialect is starlark-go with every field of `syntax.FileOptions` left at false:

- No `while`, no `set`, no recursion.
- No `if` or `for` outside a function. A comprehension at the top level is allowed.
- No second assignment to a name at the top level.
- No `load`, anywhere (FR-009).
- No bytes literal, such as `b"abc"`.

The top level can call functions, for example `ADMINS = sorted(["b", "a"])`. It runs once, when the policy loads. It sees no question and no data. After that, all its values are frozen, so a decision cannot change them.

## 2. `FACTS`

```python
FACTS = {
    "organization": {"type": "text", "required": True},
    "amount": {"type": "number", "required": False},
}
```

- p2p reads `FACTS` from the syntax tree, not from the running code. Every part is therefore a plain literal. A name, a call, a `+`, a comprehension, or brackets around a value are refused.
- The name of a fact is a text with 1 to 64 characters and no control characters **(chosen)**. A name is there one (1) time.
- `FACTS` has a maximum of sixty-four (64) facts **(chosen)**.
- Each fact has exactly the two (2) fields `"type"` and `"required"`. Both must be there. `"required"` is `True` or `False`. These two (2) words always mean true and false here, because p2p reads `FACTS` from the text of the file. If the file gives one of them another value at the top level after `FACTS`, it does not load, because the top level really runs.
- p2p-m shows exactly these fields as `facts` of the version (FR-032).

| `"type"` | JSON value that fits | What the policy gets |
|---|---|---|
| `"text"` | a text | `str` |
| `"number"` | a number | `int` or `float`, see section 6 |
| `"boolean"` | true or false | `bool` |
| `"list"` | a list with anything in it | frozen `list` |
| `"object"` | an object with anything in it | frozen `dict`, its names in the order of their bytes |

A node checks the facts of a question before it calls `evaluate` (FR-007):

| Question | Result |
|---|---|
| A required fact is missing, or it is `""`, `[]`, or `{}`. | `fact_missing_or_wrong` |
| A declared fact is `null` or has another type, also if it is not required. | `fact_missing_or_wrong` |
| A fact that is not required is missing. | The policy runs. |
| A fact that is not required is `""`, `[]`, or `{}`. | The policy runs and sees this value. |
| A fact is not declared, and every declared fact is there. | The policy runs and never sees it. The answer names it. |
| A fact is not declared, and a declared fact is missing, required or not. | `fact_missing_or_wrong`, with both names |
| A value in `facts` is nested more than 32 levels deep **(chosen)**, or a number is outside the limits of section 6. | `bad_request`, also for a fact that is not declared |

A list or an object in `facts` can hold `null`. The policy then gets `None` there.

The `message` of `fact_missing_or_wrong` has one (1) sentence for each problem. The declared facts come first, then the facts that are not declared, each group in the order of the bytes of their names.

| Problem | Sentence |
|---|---|
| missing, required or because of a fact that is not declared | `The fact X is missing.` |
| required, and empty | `The fact X is empty.` |
| null | `The fact X is null.` |
| wrong type | `The fact X must be a text.` The end is `a text`, `a number`, `true or false`, `a list`, or `an object`. |
| not declared, while a declared fact is missing | `This version does not know the fact X.` |

The first row that fits counts. A required fact of another type that is sent as `""`, `[]`, or `{}` thus gets the text `is empty`.

Example: `The fact organization is missing. This version does not know the fact organisation.`

If the policy gave an output, the `message` names the hidden facts, in the order of their bytes:

- none: `The policy gave an output.`
- one (1): `The policy gave an output. It did not see the fact month, because this version does not declare it.`
- more: `The policy gave an output. It did not see the facts month, week, because this version does not declare them.`

The operation `ask` hides every credential of p2p in the finished message (`credentials.md`, section 3). The messages with names cut a name after 64 characters. They have a maximum of ten (10) sentences or ten (10) hidden names, and then `And 3 more.` with the real number **(chosen)**. This is a sentence of its own, and always the last one of the message. The number counts the problems or the names that the message leaves out. If this cut would leave out every fact that the version does not know, the last sentence before the number names the first of them. Reason: it is probably the misspelled name (FR-007).

Example with thirteen (13) hidden facts: `The policy gave an output. It did not see the facts a, b, c, d, e, f, g, h, i, j, because this version does not declare them. And 3 more.`

## 3. `DATA`

```python
DATA = ["roles", "blocked"]
```

- `DATA` is a plain list of plain texts. Example of what is refused: `DATA = ("roles",)`.
- Each name matches `^[a-z][a-z0-9_]*$`, has a maximum of 64 characters, and is there one (1) time.
- **`DATA` and the contract of the version name exactly the same data sets, in any order.** Reason: a forgotten line `DATA` is then found at the publication, and not in the first question. A contract without data sets is `{}`.

This is the only comparison between a policy and its contract. p2p does not check whether the policy uses the right number of texts in a key, or the right fields of a value. Such a mistake makes the policy fail when it runs.

## 4. `input` and `data`

All values that a policy gets are frozen. An attempt to change one makes the policy fail.

### `input`

| Expression | Value |
|---|---|
| `input.caller` | The caller as the app sent it, a text that is not empty. |
| `input.app` | The proven ID of the app that asks, such as `"app_k3v9q2m7"`. |
| `input.facts` | The declared facts, see below. |

`input` has nothing else. It has no time, no lock, no version, and no address.

### `input.facts`

This is a type of its own, not a `dict`. `type(input.facts)` is `"facts"`.

| Expression | Declared and sent | Declared, not sent | Not declared, or not a text |
|---|---|---|---|
| `input.facts["x"]` | the value | fails | fails |
| `input.facts.get("x")` | the value | `None` | fails |
| `input.facts.get("x", 0)` | the value | `0` | fails |
| `"x" in input.facts` | `True` | `False` | fails |

- `for name in input.facts` gives the names of the facts that were sent, in the order of their bytes. `len(input.facts)` counts them. It counts as true if it is not empty.
- It has no `keys`, `values`, or `items`.

### `data`

`type(data)` is `"data"`. The only thing that a policy can do with it is `data["name"]`. The name can also come from a variable.

| Data set | `data["roles"]` |
|---|---|
| in `DATA`, and filled, also with zero (0) entries | gives the table |
| in `DATA`, and not filled | fails at once with `data_set_unavailable`, also if `.get(key, fallback)` follows (FR-034) |
| not in `DATA` | fails with `policy_failed` (FR-009) |

- `"roles" in data`, `data.get("roles")`, `len(data)`, and `for x in data` make the policy fail. Reason: a policy could otherwise treat a data set that is not filled as an empty one.
- A data set that the policy never reads in a decision does not matter for this decision, also if it is not filled.

## 5. Tables

A table is one (1) filled data set. `type(...)` is `"data_set"`.

**A key is always a tuple with exactly as many texts as the contract names, also if this is one (1).** Write `(input.caller,)` with the comma. No part is empty.

| Expression | Entry is there | Entry is not there | Key has a wrong form |
|---|---|---|---|
| `t[key]` | the value | fails | fails |
| `t.get(key)` | the value | `None` | fails |
| `t.get(key, fallback)` | the value | `fallback` | fails |
| `key in t` | `True` | `False` | fails |

- `get` takes one (1) or two (2) arguments, without names.
- `for key in t` gives the keys as tuples. The order compares the first part byte by byte, then the second part, and so on (FR-004). `("a", "z")` comes before `("ab", "a")`.
- `len(t)` is the number of entries. A table counts as true if it has an entry.
- `list(t)`, `sorted(t)`, and every other function that goes through a value get the keys.
- A table has no `keys`, `values`, or `items`. Write `[t[key] for key in t]`.
- `dict(t)` and `d.update(t)` fail. Reason: they would read a key with two (2) parts as a key and its value.
- A policy cannot return a table. It can return `[list(key) for key in t]`.

Values of entries have the shape that the contract gives:

| Shape | Value in the policy |
|---|---|
| `text` | `str` |
| `number` | `int` or `float` |
| `boolean` | `bool` |
| `list` | frozen `list` |
| `object` | frozen `dict`, its fields in the order of their bytes |

- No value is `None`. An optional field that an entry leaves out is not in the `dict`. Read it with `value.get("field")`.
- An object acts like a frozen `dict` in every way, also in `type`, `==`, and `|`, whatever form the node keeps in memory.

## 6. Numbers and texts

### Numbers

| JSON or code | In the policy |
|---|---|
| no `.`, no `e`, no `E`, such as `42` or `-7` | `int`, with all its digits |
| anything else, such as `1.0` or `1e3` | `float`, 64 bits, rounded to the nearest value |

- An `int` from JSON has a maximum of 308 digits. A `float` that is larger than 64 bits allow, such as `1e999`, is refused. In a question both are `bad_request`. In an entry both are `check_failed`.
- `1` and `1.0` are equal in Starlark, but they stay two (2) different values in storage, in a dump, and in memory. Equal values of entries are shared only if this difference is kept.
- No `int` gets larger than 1,024 bits **(chosen)**. A result above that is `limit_reached`. A number in the code above that is refused. A shift of 512 or more is `policy_failed`, because starlark-go itself refuses it.
- `float("inf")` and `float("nan")` exist in the policy, but a policy cannot return them.

p2p writes a number in an output, a dump, and a stored value in this one (1) way:

- An `int` is its digits.
- A `float` is the output of `strconv.AppendFloat(b, f, 'g', -1, 64)`, plus `.0` if that has neither `.` nor `e`. Examples: `1.0`, `0.1`, `1e+21`.

### Texts

- A text is a list of UTF-8 bytes. `len("é")` is 2, and `"é"[0:1]` is half a character. Use `codepoints()` for characters.
- `==`, `<`, and `in` compare bytes. Nothing changes the case or combines accents.
- `"1000" < "500"` is true. Declare an amount as `number`.

## 7. What a policy can use

The list of names is closed. A test compares it with `starlark.Universe` and with `AttrNames()` of each type at every upgrade of starlark-go.

A policy can define its own function or variable with any of these names, also with a refused name. The rules apply only to the built-in one.

### How cost is counted

| Term | Meaning |
|---|---|
| `n(x)` | Number of items of a list, tuple, dict, range, table, or facts. For `codepoints()` and similar, the number of bytes of the text. |
| `t(x)` | One (1) for each started 64 bytes of a text. `t("")` is 0. |
| `w(x)` | Weight. A text weighs the larger of 1 and `t(x)`. A list, tuple, or dict weighs 1 plus the weight of all keys and values in it. A function of the policy weighs as its name does. Anything else weighs 1. A value that is there two (2) times counts two (2) times. |
| `r(x)` | Estimate, in bytes, of the text that `repr(x)` gives. Text: 4 times its length, plus 2. `int`: its bits divided by 3, rounded down, plus 2. List or tuple: 3, plus 8 for each item, plus `r` of each item. Dict: 2, plus 16 for each entry, plus `r` of each key and value. Anything else: 64. |

- **Steps:** every call and every guard costs the ten (10) steps of starlark-go. A function of the policy costs ten (10) more at its start. The call of `evaluate` by p2p costs ten (10) steps in all. A turn of a loop or a comprehension costs ten (10), because starlark-go counts ten (10) steps for each jump back. A turn that ends with `break` or `return` costs 0. `and`, `or`, and a conditional expression cost 0 or 10 more, as starlark-go counts. The tables below give what comes on top. Each row for an operator is one (1) guard. A method is two (2) calls, one (1) for the read of its name and one (1) for the method.
- **Memory:** the number of bytes that an operation builds. p2p adds all of them up, and never subtracts. This limits what a decision builds in total, not what it holds at one time.
- **p2p also builds values itself, and they cost their bytes too**, with everything inside of them. Example: `["viewer"]` costs 64 + 16 + 6 = 86 bytes.
  - It builds each fact that the policy declares, before the policy starts.
  - It builds a small value of a table again at each read with `y[x]` or `get`. The read pays its steps first. A value is small if its canonical JSON has a maximum of 256 bytes. A larger value is there from the start, so a read of it costs no bytes.
- A guard checks the types first, then the memory, then the steps, and then does the work. A wrong type is thus `policy_failed`, also if the cost would be too high. This is about the types of the arguments, and not about what lies inside of them. If an operation passes both limits, the answer names the memory.
- For `%`, `format`, `repr`, `str`, and `fail`, nobody knows the size of the result before the work. The guard first checks that the estimate with `r` fits into the memory that is left. After the work, it adds the real size and not the estimate. The steps always follow the estimate.
- The bytes are those that stay. While a list or a dict grows, Go can allocate about two (2) times as much. In a measurement, a dict with 1,000 entries allocated 253 bytes for each entry in total, and a list with 10,000 calls of `append` 67 bytes for each item.
- `y[x] = v` on a dict costs 128 bytes only for an entry that starlark-go gives new memory. `setdefault`, `update`, and `|=` cost 128 bytes for each new entry. This is on purpose, because their guard counts before the call.
- A walk to find `w(x)` or `r(x)` stops as soon as it passes the limit.
- Such a walk goes down a maximum of 100,000 levels, or one quarter (1/4) of the limit of steps if that is less. A value that is deeper counts as endless, and reaches the limit. Reason: a list can contain itself.
- `r(x)` can be too low, because the name of a function can be longer than 64 bytes. While the engine writes a text, it therefore stops as soon as the real text is larger than the memory that is left.
- **Large code costs more**, because starlark-go does some work for it that it does not count. A "part" here is one (1) node that `syntax.Walk` visits. A name in nested functions counts no more than another part.
  - A function, a loop, or a comprehension with more than five hundred (500) parts costs one (1) step more for each full fifty (50) parts, at each call and at each turn. Its first line counts too: the function or the loop itself, the name and the parameters of a function, and the variable of a loop and what it goes through.
  - A function with more than thirty-two (32) parameters costs one (1) step more for each parameter, at each call.
  - In a file with more than five hundred (500) functions, each call of a function of the policy costs one (1) step more for each full fifty (50) functions. A `lambda` counts as a function too.
- For the smaller of two (2) weights, the guard moves both walks forward together, and stops as soon as it knows the smaller one. Reason: a comparison of a large value with a small one costs few steps, so it must also be little work.
- All costs in this section are **(chosen)**.

| New value | Bytes |
|---|---|
| text | its length |
| list or tuple | 64, plus 16 for each item |
| dict | 512, plus 128 for each entry after the eighth |
| key of a table, when a policy goes through the table | 32, plus 32 for each part |
| `int` above 64 bits | 32, plus one (1) for each full 8 bits |
| values that a parameter `*args` collects | 16 for each one after the eighth |
| names that a parameter `**kwargs` collects | 128 for each one after the eighth |
| function with default values, or with variables of the function around it | 16 for each of them after the eighth |
| everything else | 0. The ten (10) steps of its creation limit it. |

### Operators and statements

| Code | More steps | Bytes |
|---|---|---|
| `x + y`, texts | `t(x) + t(y)` | new text |
| `x + y`, lists or tuples | `n(x) + n(y)` | new list or tuple |
| `x += y`, list | `n(y)` | 32 for each item of `y` |
| `x * k`, text, list, or tuple | `t` or `n` of the result | the result |
| `x % y`, text | `t(x)`, plus one (1) for each started 64 bytes of `r(y)`, times the number of `%` in `x` if `y` is a dict | the result |
| `+ - * / // % & ^ ~ << >>` and `\|`, numbers | 0 | the `int` |
| `x \| y`, `x \|= y`, dicts | `w` of all keys that it copies | new dict, or 128 for each new entry |
| `-x`, `+x`, `~x`, number | 0 | the `int` |
| `x.name` | 0 | 0 |
| `==`, `!=`, `<`, `<=`, `>`, `>=` | the smaller of `w(x)` and `w(y)` | 0 |
| `x not in y` | as `x in y` | 0 |
| `x in y`, list or tuple | for each item, the smaller of `w(x)` and `w(item)` | 0 |
| `x in y`, dict, table, or facts | `w(x)` | 0 |
| `x in y`, text | `t(x) + t(y)` | 0 |
| `y[x]`, dict, table, facts, or `data` | `w(x)` | 0, but a small value of a table costs its bytes |
| `y[i]`, list, tuple, or text | 0 | 0 |
| `y[a:b:c]` | `t` or `n` of the result | the result |
| `y[x] = v` on a dict, `{x: v}`, and each entry of a dict comprehension | `w(x)` for each entry | as a dict |
| `y[i] = v` on a list | 0 | 0 |
| `a, b = x` | 0. A table also pays for its keys, see "Functions" | 0, or the keys of a table |
| `[a, b]`, `(a, b)` | one (1) for each item | as a list |
| comprehension | 10 in all for each turn, and 10 more for each item that it adds | 32 for each item of a list, or as a dict |
| `for key in table` | 10 in all for each turn, plus one (1) for each part of the key | one (1) key for each turn |
| `f(*args, **kwargs)` | `n(args) + n(kwargs)`, and `n(kwargs)` once more for each full 256 names, because starlark-go compares every name with every parameter | 16 for each item, 128 for each named one |

**Turns.** "In all" means that the ten (10) steps of starlark-go for a turn are in this number, and nothing else comes on top.

- In a comprehension, the 10 more are the guard for the item. A turn whose `if` is false costs only 10. The operators inside of the comprehension cost their own steps.
- Example: the five (5) turns of `[x for x in range(5)]` cost 100 steps. Those of `[x for x in range(5) if False]` cost 50.
- A comprehension that goes through a table also pays the row `for key in table`: one (1) step for each part of the key, and the bytes of the key.

`x in dict` with an `x` that can never be a key, such as a list, fails. starlark-go alone answers `False` there, which can hide a mistake.

### Functions

| Name | More steps | Bytes |
|---|---|---|
| `abs`, `bool`, `len`, `ord`, `chr`, `type`, `range` | 0 | the new `int` or text |
| `all`, `any` | `n(x)`, also if it stops early | 0 |
| `dict` | `w` of all keys | new dict |
| `enumerate` | `n(x)` | 64, plus 64 for each item |
| `fail` | one (1) for each started 64 bytes of `r` of its arguments | the result |
| `float`, `hash`, `int` | `t(x)` | the new `int` |
| `list`, `tuple`, `reversed` | `n(x)` | new list or tuple |
| `max`, `min` | `w` of what it compares | 0 |
| `print` | 0. It writes nothing. | 0 |
| `repr`, `str` | one (1) for each started 64 bytes of `r(x)` | the result. `str` of a text costs nothing. |
| `sorted` | `n(x)`, plus `w` of what it compares times the bits of `n(x)` | new list, two (2) times with `key` |
| `zip` | rows times (columns + 1) | 64, plus 48 for each row, plus 16 for each item |

- A function that goes through a table also pays the bytes of one (1) key for each entry, and one (1) step for each part. This applies to `list`, `tuple`, `sorted`, `reversed`, `enumerate`, `zip`, `all`, `any`, `max`, `min`, to `extend`, `+=`, and `join`, and also to `f(*table)` and `a, b = table`.
- The bits of a number are the length of its binary form. Example: 1,000 items have ten (10) bits.
- Each call of the function in `key` costs ten (10) steps, plus the steps of this function.
- `int` with a text accepts a maximum of 308 digits. A longer text is `limit_reached`.
- A range whose length does not fit into 64 bits fails. A slice of a range whose step does not fit into 64 bits fails too.
- `fail(...)` ends the policy with `policy_failed`. Its text reaches neither the app nor the record.
- The constants are `None`, `True`, and `False`.

| Refused name | Reason |
|---|---|
| `getattr`, `hasattr`, `dir` | They reach attributes that the check of names cannot see. |
| `set` | It is an option of starlark-go, not a part of every Starlark. Use a `dict`. |
| `bytes` | JSON has no such value. Texts do the same work. |

They can come later without breaking a policy. The other way round is not possible.

### Methods

| Type | Method | More steps | Bytes |
|---|---|---|---|
| dict | `get`, `pop`, `setdefault` | `w(key)` | 128 for a new entry |
| table, facts | `get` | `w(key)` | 0, but a small value of a table costs its bytes |
| dict | `items` | `n` | 64, plus 64 for each entry |
| dict | `keys`, `values` | `n` | new list |
| dict | `popitem`, `clear` | `n` | 0 |
| dict | `update` | `w` of all new keys | 128 for each new entry |
| list | `append` | 0 | 32 |
| list | `extend` | `n(y)` | 32 for each item |
| list | `insert`, `pop`, `clear` | `n` | 32 for `insert` |
| list | `index`, `remove` | as `x in list` | 0 |
| text | `startswith`, `endswith`, `find`, `rfind`, `index`, `rindex`, `count`, `removeprefix`, `removesuffix` | `t` of the text and of the arguments. A tuple of texts in `startswith` or `endswith` costs its `w` | 0 |
| text | `isalnum`, `isalpha`, `isdigit`, `islower`, `isspace`, `istitle`, `isupper` | `t` | 0 |
| text | `lower`, `upper`, `capitalize`, `title` | `t` | two (2) times the text |
| text | `strip`, `lstrip`, `rstrip` | `t`, times the length of the argument if there is one. An empty argument counts as 1 | 0 |
| text | `partition`, `rpartition` | `t` | 128 |
| text | `split`, `rsplit`, `splitlines` | `t` | 64, plus 48 for each piece |
| text | `join` | `n(x)`, plus `t` of the result | the result |
| text | `replace` | `t` of the text and of the result | the result |
| text | `format` | `t` of the text, plus one (1) for each started 64 bytes of `r` of each argument, for each use of it | the result |
| text | `elems`, `elem_ords`, `codepoints`, `codepoint_ords` | `t` | 0 |

- These are all methods of starlark-go for these three (3) types.
- After a dot, only these names and `caller`, `app`, and `facts` are allowed. Any other name is refused when p2p checks the file, for example `data.roles` or `input.user`.
- A method that exists, but not for this type, makes the policy fail. Example: `data["roles"].keys()`.

## 8. The check of a file

p2p-m, p2p-d, and the command `p2p check` use the same code for this. It is the engine in `internal/p2p-d/adapters/repos/v1/engine` of the repository `p2p-d`. p2p-m uses its tracked copy of this code in `third_party/p2p-d/`. All of them run these stages in order. The first stage that finds a problem ends the check. The stages 1, 2, 3, and 5 give one (1) problem. Stage 4 gives all of them, sorted by line, then by column, then by text, with a maximum of one hundred (100).

These stages give only the texts about the policy. The texts about the contract come after them, also if a stage found a problem. A load has another order (`data-model.md`, sections 11 and 16). Together they are a maximum of one hundred (100) (`data-model.md`, sections 9 and 11).

1. **Bytes:** not empty, size, UTF-8, no zero byte, no byte order mark, no character that hides code, no mix of tabs and spaces at the beginning of the lines.
2. **Parsing.** Only the parser of starlark-go.
3. **Number of parts.**
4. **Rules on the syntax tree:** `load`, names, attributes, `FACTS`, `DATA`, `evaluate`, and the names in the contract. If the contract has a mistake of its own, p2p leaves out the comparison with it.
   - The mistakes of the resolver of starlark-go belong here too, all of them, also those with the text `The code is not valid Starlark: <text>.` Example: a file with `return` at the top level and an unknown name gives both texts.
   - If this document has a text of its own for a place, p2p leaves out what the resolver says about the same line and column. Example: `while` at the top level gives only `A policy cannot use while.`
5. **Loading:** put in the guards, compile, run the top level, count all values, freeze them.

### Form of a problem

`Line <number> of the policy: <text>`. Lines count from one (1). A problem without a place of its own has line 1.

- p2p-m puts these texts into `details`. Example: `Line 1 of the policy: A policy cannot import code with load.`
- A node that loads a document puts `Lock <ID>, version <number>, ` in front, and makes the first letter of the text small. Example: `Lock lock_b7x4t1n8, version 1, line 6 of the policy: The file ends too early.` The texts about the contract get the same place in front.

### Texts

`X` is a name from the file.

| Text | When | Line |
|---|---|---|
| `The file is empty.` | zero (0) bytes | 1 |
| `The file has more than 262,144 bytes.` | | 1 |
| `The file is not valid UTF-8.` | | of the first wrong byte |
| `The file has a zero byte.` | | of the first zero byte |
| `The file begins with a byte order mark.` | | 1 |
| `The file has the character U+000D, which can hide code from a reader.` | one of the characters of section 1. The text names the first one with its number. | of this character |
| `The file has tabs and spaces at the beginning of its lines, which can hide code from a reader.` | one line begins with a tab, and the same line or another one with a space | the first one after which both are there |
| `The file ends too early.` | the parser stops on a line after the last line that has text | of the parser |
| `The code is not valid Starlark: <text>.` | every other mistake from the parser or the resolver of starlark-go. `<text>` is theirs and can change with an upgrade. p2p cuts it after 1,000 bytes. | theirs |
| `The code has more than 100,000 parts.` | | 1 |
| `A policy cannot import code with load.` | | of `load` |
| `A name has the character U+0430. A name can only have the letters a to z and A to Z, digits, and _.` | a name with another character than those of section 1. The text names the first one with its number. For this name, it replaces the texts `The name X does not exist.`, `A policy cannot read .X.`, and `A policy cannot assign to .X.` | of the name |
| `A policy cannot use X.` | `set`, `bytes`, a bytes literal (`X` is `bytes`), `getattr`, `hasattr`, `dir`, `while` | of the name |
| `The name X does not exist.` | | of the name |
| `The name X is defined two (2) times.` | two (2) assignments at the top level | of the second |
| `A policy cannot read .X.` | the name after a dot is not allowed | of the name |
| `A policy cannot assign to .X.` | the target of an assignment, such as `input.caller = "a"`. This text then replaces the one above. | of the name |
| `The number is too long.` | a whole number above 1,024 bits | of the number |
| `The policy needs one plain assignment FACTS = {...}.` | `FACTS` is missing or made in another way | 1, or where it is made |
| `FACTS must be a plain dictionary.` | | of the value |
| `FACTS has more than sixty-four (64) facts.` | | of the value |
| `The name of a fact must be a plain text.` | | of the name |
| `The name of a fact must have 1 to 64 characters, and no control characters.` | | of the name |
| `The fact X is there two (2) times.` | | of the second |
| `The fact X needs exactly "type" and "required".` | another form, or a missing or unknown field | of the value |
| `The type of the fact X must be "text", "number", "boolean", "list", or "object".` | | of the type |
| `The field required of the fact X must be True or False.` | | of the name of the field |
| `DATA must be a plain list of names.` | | of the value |
| `The name of a data set must be a plain text.` | | of the name |
| `The name X is not valid for a data set.` | | of the name |
| `The data set X is there two (2) times in DATA.` | | of the second |
| `The contract has no data set X.` | `DATA` names it, the contract does not | of the name |
| `The contract has the data set X, but DATA does not name it.` | | of the first name in `DATA`, line and column. Without a name: line 1, column 1. Examples without a name: `DATA` is missing, or `DATA = []` |
| `The policy needs one function evaluate(input, data).` | missing, or not a `def` at the top level | 1, or where it is made |
| `The function evaluate must have exactly the parameters input and data.` | other names, number, or defaults | of `def` |
| `The code at the top level stops with a mistake: <text>.` | loading fails. `<text>` is from starlark-go or from p2p, a maximum of 1,000 bytes. | of the innermost line of the file. For a key that is there two (2) times in a dict literal, it is the line of the opening bracket |
| `The code at the top level does too much work.` | also for a number above 1,024 bits | same, or 1 if the walk before the freezing finds it |
| `The code at the top level uses too much memory.` | | same |

**Example with several texts on one line.** Line 2 is `DATA = ["a", "b"]`, and the contract has only `c`. The texts are, in this order, and all with line 2:

1. `The contract has no data set a.`
2. `The contract has the data set c, but DATA does not name it.`
3. `The contract has no data set b.`

The first two (2) have the same place, so their texts decide. The third one stands further to the right.

### Loading counts work, never time

A busy node must reach the same verdict as p2p-m. Loading therefore never looks at the clock. This also holds for every guard and every walk that runs while a file loads. The limits of loading depend only on the size of the file. They are fixed, and no setting changes them:

| Limit of loading | Value |
|---|---|
| steps | 10,000, plus 10 for each byte of the file |
| memory | 4,096 bytes, plus 64 for each byte of the file |

- Reason for the memory: a node keeps the result of loading as long as the policy exists. With a fixed limit of some MiB, many tiny files could fill the memory of every node. The number 64 does not let in every list of small literal dicts. Measured: `{"a": 0}, ` two thousand (2,000) times loads. `{"a":0},` without a space five hundred (500) times does not load, and neither do 24 times `{},`.
- After the top level has run, p2p walks through all its values before it freezes them. This walk costs `w(x)` steps for each global value, from the same limit. Here a function also weighs its default values and the variables that it holds, and a bound method weighs its value, because starlark-go freezes these too. Reason: starlark-go freezes a value again for each place where it is, so nested shared tuples would take forever.
- Without a limit of time, every built-in function must have its guard. One (1) function without a guard can stop a node.
- **Keys that land in the same place cost more while a file loads.** This applies to a dict with more than sixty-four (64) entries, in which more than thirty-two (32) keys have the same low sixteen (16) bits of their hash. A search for such a key then costs one (1) step more for each of these keys. In the walk before the freezing, such a group costs the square of its size. Reason: a file can choose numbers as keys so that each search looks at all of them. One such file loaded for more than one hundred (100) seconds. In a decision, the limit of time ends such work. For a text and for the name of a function, p2p counts with a fixed hash (FNV-1a with 32 bits), and not with the one of starlark-go. That one differs from process to process, and every node must reach the same verdict.
- p2p compiles equal files one (1) time (FR-063). It checks `DATA` against the contract for each version, because equal files can have different contracts.
- No later release can lower these limits or raise a cost of section 7, because a stored version must still load (FR-053). A higher limit or a lower cost is also a risk: a newer p2p-m would accept a file that an older node refuses. All nodes must therefore have the new value one (1) release before p2p-m uses it.

## 9. Limits of a decision

| Limit | Default | Setting |
|---|---|---|
| time | 100 ms | `decision_time` |
| work | 100,000 steps | `decision_steps` |
| memory that it builds up | 4 MiB (4,194,304 bytes) | `decision_memory` |
| size of the output as JSON | 64 KiB (65,536 bytes) **(chosen)** | none |
| nesting of the output | 32 levels **(chosen)** | none |

- Each of them ends only this one (1) question, with `limit_reached` (FR-011).
- A limit is reached only above it. Exactly the limit passes, for steps and for memory. This also holds while a file loads. With 100,000 steps, a loop has fewer than 10,000 turns.
- Except for time, the same question on the same bundle always reaches the same limit.
- A text, a number, `true`, `false`, and `null` have zero (0) levels. `[]` and `{}` have one (1) level, and each list or object around them adds one (1). The levels of a fact count in the same way, from the value of the fact. A list that contains itself is therefore `limit_reached`.
- The engine remembers the reason for a stop in a value of its own. It does not read the text of an error, because starlark-go has no type for "too many steps". It looks at this value after `evaluate` has returned and before it converts the output, and again before it gives the output back.

### How the engine finds the end of the time

Nothing runs beside a decision to watch its time. The decision itself looks at the clock. The time begins when the engine starts to work on the question. This is after the question got its free place, so the wait for this place does not count. The time ends when the output is ready as JSON.

The engine looks at these moments:

1. **Every 1,000 steps (chosen).** The engine gives `thread.SetMaxExecutionSteps` the next stop. This is the count of steps at that moment plus 1,000, but never more than `decision_steps` plus one (1). When the count reaches the stop, starlark-go calls `thread.OnMaxSteps`. This function first compares the count with `decision_steps`, and then looks at the clock. If a limit is reached, it remembers the reason and calls `thread.Cancel`. Otherwise it sets the next stop.
2. **Inside expensive operations.** A guard whose operation costs 1,000 steps or more also looks at the clock, after its check of the steps and before the work. A loop in the code of p2p looks again after every 1,000 values **(chosen)**. Examples are the walks for `w(x)` and `r(x)`, and the conversion of the output.
3. **At the end.** The engine looks one (1) more time when the output is ready. An output that comes too late is `limit_reached`, and the app never gets it.

- A guard adds its steps to `thread.Steps`. It compares the sum with `decision_steps`, never with the next stop.
- If a guard or a walk finds that a limit is reached, it remembers the reason and returns an error, and does not do the work. `thread.Cancel` alone is not enough there, because starlark-go looks at it only after the function has returned.
- After `evaluate` has returned, `thread.Cancel` has no effect. The conversion of the output and the last look therefore end the decision themselves.
- A single operation of starlark-go, such as `x * k`, cannot stop in the middle. Its guard checks steps and memory before the work, so these two (2) limits also limit how long it takes. A decision can thus end later than `decision_time`, by the length of one (1) such operation.
- While a file loads, there is only one (1) stop, the limit of steps from section 8 plus one (1). `thread.OnMaxSteps` then remembers the reason and calls `thread.Cancel`. Nothing looks at the clock.

## 10. Output

| Starlark | JSON |
|---|---|
| `True`, `False` | `true`, `false` |
| `None`, also from a policy without `return` | `null` |
| `int`, `float` | a number, see section 6 |
| `str` | a text |
| `list`, `tuple` | a list |
| `dict` | an object, in the order in which the policy added the names. Every key is a `str`. |

Everything else is `policy_failed`: a function, a `range`, a table, `data`, `input`, `input.facts`, the result of `elems()` and similar, a number that is not finite, a text that is not valid UTF-8, and a `dict` with a key that is not a text. This also applies deep inside a list.

Only exactly `true` opens a block (FR-022). `1`, `"true"`, and `[true]` do not.

## 11. What each problem becomes

### In a question to a node

| What happens | Cause | State code | `message` |
|---|---|---|---|
| A fact does not fit `FACTS`. | `fact_missing_or_wrong` | `dev/p-p2pd-0001-422-06` | names the facts, never a value |
| The policy reads a declared data set that is not filled. | `data_set_unavailable` | `dev/p-p2pd-0001-422-07` | `The policy needs data that this node does not have.` It never names the data set (FR-006). |
| The file of this version did not pass the check on this node. | `policy_not_loaded` | `dev/p-p2pd-0001-422-08` | `This node cannot load version 1.` |
| Any mistake while `evaluate` runs, a call of `fail`, or an output that JSON does not have. | `policy_failed` | `dev/p-p2pd-0001-422-09` | `Version 1 stopped with a mistake.` |
| Time | `limit_reached` | `dev/p-p2pd-0001-422-0a` | `Version 1 used too much time.` |
| Steps, or a number above 1,024 bits | `limit_reached` | `dev/p-p2pd-0001-422-0a` | `Version 1 used too much work.` |
| Memory | `limit_reached` | `dev/p-p2pd-0001-422-0a` | `Version 1 used too much memory.` |
| Size or nesting of the output | `limit_reached` | `dev/p-p2pd-0001-422-0a` | `Version 1 returned too much.` |

- The first problem wins. Starlark has no way to catch an error.
- The answer has the state code and the `message`, and does not name the cause. The decision record has the cause in `result` (`records.md`, section 2.2).
- For `policy_failed`, the decision record names the line (FR-013). It is the innermost line of the policy file at that moment, also if a built-in function failed. For a wrong output, it is the line of `def evaluate`.
- The text of the mistake goes nowhere, because it can hold the value of a fact or an entry. This includes the text of `fail`.
- **A panic while a policy runs** is `policy_failed`, with the line of `def evaluate`, and the node continues.
- A panic anywhere else during a question is a mistake in the code of p2p, and has no state code. `credentials.md`, section 9, says what the service then does.

### When someone gives p2p a file

| Request | Problem in the file | Result |
|---|---|---|
| publish a version | any text of section 8 | `dev/p-p2pm-000f-422-07` (`check_failed`). Nothing changes. |
| share a policy | same | `dev/p-p2pm-000j-422-05` (`check_failed`). Nothing changes. |
| load a bundle into a standalone node | same | `dev/p-p2pd-0003-422-05` (`check_failed`). The node keeps its old bundle. |
| a node pulls a bundle from the storage, or reads its saved bundle at its start | same, for example after a change of the release | The node uses the bundle. Only questions about this version get `policy_not_loaded`. The node is degraded. The command `pull_bundle` tries again every minute (FR-052). |
| p2p-m loads the bundle before a save | same | p2p-m leaves out a version that this save adds. Only the request that published it gets 503 (`not_ready`), and the other changes are saved. An older version stops nothing. p2p-m is then degraded (`storage-format.md`, section 8.1). |

**A panic during the check of a file** counts as a problem of this file: `The code at the top level stops with a mistake: p2p has a mistake.`, with line 1. The table above then applies. Reason: one (1) file must not keep a node from taking a bundle, or stop p2p-m.

## 12. The built-in policy `caller_listed/1`

The file has exactly these bytes, with one (1) line end after the last line. It never changes (FR-061).

```python
FACTS = {}
DATA = ["callers"]

def evaluate(input, data):
    return data["callers"].get((input.caller,), False)
```

SHA-256 of the file: `20d059dd0b93316a2a6a8eb16e6a30fdfb348a36d9be06e442b5e325107bc36c`

The contract:

```json
{
  "callers": {
    "description": "Who gets in. The value true lets the caller in, and the value false keeps the caller out.",
    "key": ["caller"],
    "value": {"type": "boolean"}
  }
}
```

It passes the same check as every other file. Samples B01 to B05 are its tests. The examples in `p2p-m.openapi.yml` show the same bytes.

## 13. Common mistakes that can open a block

The documentation for teams shows this list (FR-009). Each of these runs without a failure. Section 15 has two (2) complete policies that avoid them.

| Mistake | What happens | Safe way |
|---|---|---|
| `if input.facts["verified"]:` with a fact of the type `text` | Everyone gets in, because the text `"false"` counts as true. | Declare the fact as `boolean`. |
| `if input.facts["blocked"] == "true": return False` with a fact of the type `text` | A blocked caller gets in if the app sends `"True"` or `"yes"`. | Declare the fact as `boolean`. |
| `"admin" in role`, and `role` is a text | True for `"not-an-admin"`. | `role == "admin"`, or give the value the shape `list`. |
| `return not data["blocked"].get(key)` | A caller without an entry gets in. This also happens if someone filled the data set with another kind of ID. | List who gets in, not who stays out. |
| `value.get("suspended", False)` with a misspelled field | Nobody is ever suspended. | `value["suspended"]`, and make the field required in the contract. |
| `role == "admin" or "owner"` as a condition | Always true. | `role in ["admin", "owner"]` |
| `a or b and c` | Means `a or (b and c)`. | Write the brackets. |
| `input.facts["amount"] < "500"` with a text | Compares bytes, so `"1000"` is less. | Declare `number`. |
| `data["roles"].get((input.caller,), [])` for the things of an organization | An admin of one organization is an admin in every other one too. | Put the organization into the key: `(input.facts["organization"], input.caller)`. |

## 14. Samples

These are test files in the repository `p2p-d`, in the folder `testdata/` of the engine. The names stay. The column "Ran" says whether the sample ran with starlark-go at the pinned commit when this document was written, with a small test program that has the types of sections 4 and 5 and the rules of section 8, but no guards.

Unless a case says something else, the app is `app_k3v9q2m7`, and the limits are the defaults. `-` means that this column does not matter. A name such as `policy_failed` under "Expected" is the cause (section 11).

### Contracts

#### C00
```json
{}
```
#### C01
```json
{"roles": {"description": "Who has which role.", "key": ["organization", "user"], "value": {"type": "list", "items": {"type": "text"}}}}
```
#### C02
```json
{"callers": {"description": "Who gets in. The value true lets the caller in, and the value false keeps the caller out.", "key": ["caller"], "value": {"type": "boolean"}}}
```
#### C03
```json
{"limits": {"description": "How much a user can spend.", "key": ["user"], "value": {"type": "object", "fields": {"max": {"type": "number"}, "note": {"type": "text", "optional": true}}}}}
```
#### C04
```json
{"roles": {"description": "Who has which role.", "key": ["organization", "user"], "value": {"type": "list", "items": {"type": "text"}}}, "blocked": {"description": "Who is blocked.", "key": ["user"], "value": {"type": "boolean"}}}
```

### Data

#### D00
```json
{}
```
#### D01
```json
{"roles": [{"key": ["acme", "42"], "value": ["billing-admin"]}, {"key": ["acme", "43"], "value": ["viewer"]}, {"key": ["ab", "7"], "value": []}, {"key": ["a", "9"], "value": ["billing-admin", "viewer"]}]}
```
#### D02
```json
{"roles": []}
```
#### D03
```json
{"callers": [{"key": ["billing-worker"], "value": true}, {"key": ["old-worker"], "value": false}]}
```
#### D04
```json
{"limits": [{"key": ["42"], "value": {"note": "raised", "max": 1000}}, {"key": ["43"], "value": {"max": 1.0}}, {"key": ["44"], "value": {"max": 9007199254740993}}]}
```

### Policies

#### P01
```python
FACTS = {"organization": {"type": "text", "required": True}}
DATA = ["roles"]

def evaluate(input, data):
    key = (input.facts["organization"], input.caller)
    return "billing-admin" in data["roles"].get(key, [])
```
#### P02
The file of `caller_listed/1`.
```python
FACTS = {}
DATA = ["callers"]

def evaluate(input, data):
    return data["callers"].get((input.caller,), False)
```
#### P03
```python
FACTS = {
    "amount": {"type": "number", "required": True},
    "note": {"type": "text", "required": False},
    "owner": {"type": "object", "required": False},
    "tags": {"type": "list", "required": False},
    "urgent": {"type": "boolean", "required": False},
}

def evaluate(input, data):
    return {
        "app": input.app,
        "amount": input.facts["amount"],
        "names": list(input.facts),
        "count": len(input.facts),
        "has_note": "note" in input.facts,
        "note": input.facts.get("note", "none"),
        "owner": input.facts.get("owner"),
    }
```
#### P04
```python
FACTS = {"organization": {"type": "text", "required": False}}

def evaluate(input, data):
    if input.caller == "index":
        return input.facts["team"]
    if input.caller == "get":
        return input.facts.get("team", "x")
    if input.caller == "in":
        return "team" in input.facts
    if input.caller == "absent":
        return input.facts["organization"]
    if input.caller == "change":
        input.facts["organization"] = "acme"
    return True
```
#### P05
```python
FACTS = {}
DATA = ["roles"]

def evaluate(input, data):
    if input.caller == "undeclared":
        return data["teams"].get(("acme", "42"), [])
    if input.caller == "get on data":
        return data.get("roles")
    if input.caller == "in on data":
        return "roles" in data
    if input.caller == "text key":
        return data["roles"].get("acme", [])
    if input.caller == "short key":
        return data["roles"].get(("acme",), [])
    if input.caller == "number in key":
        return ("acme", 42) in data["roles"]
    if input.caller == "empty part":
        return ("acme", "") in data["roles"]
    if input.caller == "no entry":
        return data["roles"][("acme", "99")]
    if input.caller == "no fallback":
        return data["roles"].get(("acme", "99"))
    if input.caller == "keys":
        return data["roles"].keys()
    if input.caller == "order":
        return [list(key) for key in data["roles"]]
    if input.caller == "size":
        return [len(data["roles"]), bool(data["roles"])]
    if input.caller == "change":
        data["roles"][("acme", "42")].append("owner")
    if input.caller == "the table":
        return data["roles"]
    return True
```
#### P06
```python
FACTS = {}
DATA = ["limits"]

def evaluate(input, data):
    value = data["limits"][(input.caller,)]
    return [value["max"], value["max"] + 1, value["max"] == 1, value.get("note"), list(value)]
```
#### P07
```python
FACTS = {"value": {"type": "list", "required": False}}

def evaluate(input, data):
    if input.caller == "echo":
        return input.facts["value"]
    if input.caller == "nothing":
        return
    if input.caller == "tuple":
        return (1, (2.0, "a"), {"b": 1, "a": None})
    if input.caller == "number as name":
        return {1: "a"}
    if input.caller == "function":
        return [evaluate]
    if input.caller == "range":
        return range(3)
    if input.caller == "infinite":
        return 1e308 * 10
    if input.caller == "half a character":
        return "é"[0:1]
    if input.caller == "itself":
        x = []
        x.append(x)
        return x
    if input.caller == "one is not true":
        return 1
    return input.facts
```
#### P08
```python
FACTS = {}
SEEN = []

def again(n):
    return again(n - 1)

def evaluate(input, data):
    if input.caller == "loop":
        for i in range(1000000):
            pass
    if input.caller == "global":
        SEEN.append(input.caller)
    if input.caller == "recursion":
        return again(3)
    if input.caller == "fail":
        fail("the caller is", input.caller)
    if input.caller == "print":
        print(input.caller)
    if input.caller == "zero":
        return 1 // 0
    return True
```
#### P09
```python
FACTS = {}
DATA = ["blocked", "roles"]

def evaluate(input, data):
    if input.caller == "root":
        return True
    if data["blocked"].get((input.caller,), False):
        return False
    return ("acme", input.caller) in data["roles"]
```
#### P10
```python
FACTS = {}
ADMINS = sorted(["b", "a"])

def set(x):
    return x

def evaluate(input, data):
    return [set(ADMINS), "é".upper(), len("é"), "a,b".split(","), "{}-{}".format(1, "x"), "%s" % 2.0, "1000" < "500"]
```

#### P11
```python
FACTS = {}

def evaluate(input, data):
    x = []
    for i in range(int(input.caller) - 1):
        x = [x]
    return x
```
#### P12
```python
FACTS = {}
RULES = [
    {"a": 0}, {"a": 1}, {"a": 2}, {"a": 3}, {"a": 4}, {"a": 5}, {"a": 6}, {"a": 7}, {"a": 8}, {"a": 9},
    {"a": 10}, {"a": 11}, {"a": 12}, {"a": 13}, {"a": 14}, {"a": 15}, {"a": 16}, {"a": 17}, {"a": 18}, {"a": 19},
    {"a": 20}, {"a": 21}, {"a": 22}, {"a": 23}, {"a": 24}, {"a": 25}, {"a": 26}, {"a": 27}, {"a": 28}, {"a": 29},
    {"a": 30}, {"a": 31}, {"a": 32}, {"a": 33}, {"a": 34}, {"a": 35}, {"a": 36}, {"a": 37}, {"a": 38}, {"a": 39},
    {"a": 40}, {"a": 41}, {"a": 42}, {"a": 43}, {"a": 44}, {"a": 45}, {"a": 46}, {"a": 47}, {"a": 48}, {"a": 49},
    {"a": 50}, {"a": 51}, {"a": 52}, {"a": 53}, {"a": 54}, {"a": 55}, {"a": 56}, {"a": 57}, {"a": 58}, {"a": 59},
    {"a": 60}, {"a": 61}, {"a": 62}, {"a": 63}, {"a": 64}, {"a": 65}, {"a": 66}, {"a": 67}, {"a": 68}, {"a": 69},
    {"a": 70}, {"a": 71}, {"a": 72}, {"a": 73}, {"a": 74}, {"a": 75}, {"a": 76}, {"a": 77}, {"a": 78}, {"a": 79},
    {"a": 80}, {"a": 81}, {"a": 82}, {"a": 83}, {"a": 84}, {"a": 85}, {"a": 86}, {"a": 87}, {"a": 88}, {"a": 89},
    {"a": 90}, {"a": 91}, {"a": 92}, {"a": 93}, {"a": 94}, {"a": 95}, {"a": 96}, {"a": 97}, {"a": 98}, {"a": 99},
]

def evaluate(input, data):
    return len(RULES)
```

### Policies that need guards

#### H01
```python
FACTS = {}
DATA = ["roles"]

def evaluate(input, data):
    if input.caller == "long text":
        return len("a" * 500000000)
    if input.caller == "all":
        return all(range(1, 1 << 62))
    if input.caller == "shared":
        x = (1,)
        y = (1,)
        for i in range(60):
            x = (x, x)
            y = (y, y)
        return x == y
    if input.caller == "print shared":
        x = (1,)
        for i in range(60):
            x = (x, x)
        return str(x)
    if input.caller == "doubling":
        x = ["a"]
        for i in range(40):
            x += x
        return len(x)
    if input.caller == "big number":
        x = 3
        for i in range(40):
            x = x * x
        return x > 0
    if input.caller == "replace":
        return len(("a" * 100000).replace("", "b" * 100000))
    if input.caller == "list as key":
        return ["a"] in {"a": True}
    if input.caller == "dict of a table":
        return dict(data["roles"])
    return True
```
#### H02
```python
FACTS = {}
A = (1,)
B = [A for i in range(3)]
C = "a" * 100000

def evaluate(input, data):
    return True
```
#### H03
```python
FACTS = {}

def nest():
    x = (1,)
    for i in range(60):
        x = (x, x)
    return x

DEEP = nest()

def evaluate(input, data):
    return True
```

### Files that are refused

#### R01
```python
load("roles.star", "ROLES")
FACTS = {}

def evaluate(input, data):
    return input.caller in ROLES
```
#### R02
```python
FACTS = {"organization": {"type": "text", "required": True}}

def evaluate(input, data):
    key = (input.facts["organization"], input.caller)
    return "billing-admin" in data["roles"].get(key, [
```
#### R03
```python
FACTS = {}

def evaluate(input, data)
    return True
```
#### R04
```python
def evaluate(input, data):
    return True
```
#### R05
```python
NAME = "organization"
FACTS = {
    NAME: {"type": "text", "required": True},
    "a": {"type": "text"},
    "b": {"type": "string", "required": True},
    "c": {"type": "text", "required": 1},
    "d": {"type": "list", "required": False},
    "d": {"type": "list", "required": False},
    "": {"type": "text", "required": True},
}

def evaluate(input, data):
    return True
```
#### R06
```python
FACTS = dict()

def evaluate(input, data):
    return True
```
#### R07
```python
FACTS = {}
FACTS = {}

def evaluate(input, data):
    return True
```
#### R08
```python
FACTS = {}
DATA = ("roles",)

def evaluate(input, data):
    return True
```
#### R09
```python
FACTS = {}
DATA = ["roles", "Roles", "roles", "teams"]

def evaluate(input, data):
    return True
```
#### R10
```python
FACTS = {"organization": {"type": "text", "required": True}}

def evaluate(input, data):
    key = (input.facts["organization"], input.caller)
    return "billing-admin" in data["roles"].get(key, [])
```
#### R11
```python
FACTS = {}

def check(input, data):
    return True
```
#### R12
```python
FACTS = {}

def evaluate(input, data = None):
    return True
```
#### R13
```python
FACTS = {}

evaluate = lambda input, data: True
```
#### R14
```python
FACTS = {}

def evaluate(input, data):
    x = set([input.caller])
    y = getattr(input, "caller")
    z = b"abc"
    return roles
```
#### R15
```python
FACTS = {}

def evaluate(input, data):
    input.caller = "root"
    return data.roles[input.user]
```
#### R16
```python
FACTS = {}

def evaluate(input, data):
    while True:
        pass
```
#### R17
```python
FACTS = {}
LIST = [1, 2]
THIRD = LIST[2]

def evaluate(input, data):
    return True
```
#### R18
```python
FACTS = {}
MANY = all(range(1, 100000))

def evaluate(input, data):
    return True
```

### Cases of the check

The contract is the one of the version. The expected text leaves out `Line N of the policy: ` and gives the line in front. An end with `...` means that the rest of the text comes from starlark-go, and the test does not compare it.

| Case | File | Contract | Expected | Ran |
|---|---|---|---|---|
| K01 | P01 | C01 | loads | yes |
| K02 | P01 | C00 | 2: `The contract has no data set roles.` | yes |
| K03 | P01 | C04 | 2: `The contract has the data set blocked, but DATA does not name it.` | yes |
| K04 | P02 | C02 | loads | yes |
| K05 | P09 | C04 | loads | yes |
| K06 | P10 | C00 | loads | yes |
| K07 | R01 | C00 | 1: `A policy cannot import code with load.` | yes |
| K08 | R02 | C01 | 6: `The file ends too early.` | yes |
| K09 | R03 | C00 | 4: `The code is not valid Starlark: ...` | yes |
| K10 | R04 | C00 | 1: `The policy needs one plain assignment FACTS = {...}.` | yes |
| K11 | R05 | C00 | 3: `The name of a fact must be a plain text.`<br>4: `The fact a needs exactly "type" and "required".`<br>5: `The type of the fact b must be "text", "number", "boolean", "list", or "object".`<br>6: `The field required of the fact c must be True or False.`<br>8: `The fact d is there two (2) times.`<br>9: `The name of a fact must have 1 to 64 characters, and no control characters.` | yes |
| K12 | R06 | C00 | 1: `FACTS must be a plain dictionary.` | yes |
| K13 | R07 | C00 | 2: `The name FACTS is defined two (2) times.` | yes |
| K14 | R08 | C01 | 2: `DATA must be a plain list of names.` | yes |
| K15 | R09 | C01 | 2: `The name Roles is not valid for a data set.`<br>2: `The data set roles is there two (2) times in DATA.`<br>2: `The contract has no data set teams.` | yes |
| K16 | R10 | C01 | 1: `The contract has the data set roles, but DATA does not name it.` | yes |
| K17 | R11 | C00 | 1: `The policy needs one function evaluate(input, data).` | yes |
| K18 | R12 | C00 | 3: `The function evaluate must have exactly the parameters input and data.` | yes |
| K19 | R13 | C00 | 3: `The policy needs one function evaluate(input, data).` | yes |
| K20 | R14 | C00 | 4: `A policy cannot use set.`<br>5: `A policy cannot use getattr.`<br>6: `A policy cannot use bytes.`<br>7: `The name roles does not exist.` | yes |
| K21 | R15 | C00 | 4: `A policy cannot assign to .caller.`<br>5: `A policy cannot read .roles.`<br>5: `A policy cannot read .user.` | yes |
| K22 | R16 | C00 | 4: `A policy cannot use while.` | yes |
| K23 | R17 | C00 | 3: `The code at the top level stops with a mistake: ...` | yes |
| K24 | R18 | C00 | 2: `The code at the top level does too much work.` | no, needs guards |
| K25 | H02 | C00 | 4: `The code at the top level uses too much memory.` | no, needs guards |
| K26 | H03 | C00 | 1: `The code at the top level does too much work.` | no, needs guards |
| K27 | P12 | C00 | loads | no, needs guards |

The test makes these four (4) files itself, because a document cannot show them. The contract is C00.

| Case | File | Expected | Ran |
|---|---|---|---|
| G01 | zero (0) bytes | 1: `The file is empty.` | yes |
| G02 | the bytes `EF BB BF`, then R11 | 1: `The file begins with a byte order mark.` | yes |
| G03 | `FACTS = {}`, a line end, and the byte `FF` | 2: `The file is not valid UTF-8.` | yes |
| G04 | 262,145 times the character `#` | 1: `The file has more than 262,144 bytes.` | yes |

### Cases of a decision

| Case | File | Contract | Data | Caller | Facts | Expected | Ran |
|---|---|---|---|---|---|---|---|
| A01 | P01 | C01 | D01 | `42` | `{"organization": "acme"}` | output `true` | yes |
| A02 | P01 | C01 | D01 | `43` | `{"organization": "acme"}` | output `false` | yes |
| A03 | P01 | C01 | D01 | `42` | `{"organization": "other"}` | output `false` | yes |
| A04 | P01 | C01 | D02 | `42` | `{"organization": "acme"}` | output `false` | yes |
| A05 | P01 | C01 | D00 | `42` | `{"organization": "acme"}` | `data_set_unavailable` | yes |
| A06 | P01 | C01 | D01 | `42` | `{}` | `fact_missing_or_wrong` (organization) | yes |
| A07 | P01 | C01 | D01 | `42` | `{"organization": ""}` | `fact_missing_or_wrong` (organization) | yes |
| A08 | P01 | C01 | D01 | `42` | `{"organization": null}` | `fact_missing_or_wrong` (organization) | yes |
| A09 | P01 | C01 | D01 | `42` | `{"organization": 7}` | `fact_missing_or_wrong` (organization) | yes |
| A10 | P01 | C01 | D01 | `42` | `{"organisation": "acme"}` | `fact_missing_or_wrong` (organisation, organization) | yes |
| A11 | P01 | C01 | D01 | `42` | `{"organization": "acme", "month": 12}` | output `true`, hidden (month) | yes |
| B01 | P02 | C02 | D03 | `billing-worker` | `{}` | output `true` | yes |
| B02 | P02 | C02 | D03 | `old-worker` | `{}` | output `false` | yes |
| B03 | P02 | C02 | D03 | `unknown` | `{}` | output `false` | yes |
| B04 | P02 | C02 | D00 | `billing-worker` | `{}` | `data_set_unavailable` | yes |
| B05 | P02 | C02 | D03 | `billing-worker` | `{"month": 12}` | output `true`, hidden (month) | yes |
| F01 | P03 | C00 | D00 | `42` | `{"amount": 0}` | output `{"app":"app_k3v9q2m7","amount":0,"names":["amount"],"count":1,"has_note":false,"note":"none","owner":null}` | yes |
| F02 | P03 | C00 | D00 | `42` | `{"owner": {"z": 1, "a": null}, "note": "", "amount": 1.50}` | output `{"app":"app_k3v9q2m7","amount":1.5,"names":["amount","note","owner"],"count":3,"has_note":true,"note":"","owner":{"a":null,"z":1}}` | yes |
| F03 | P03 | C00 | D00 | `42` | `{"amount": 1, "urgent": null}` | `fact_missing_or_wrong` (urgent) | yes |
| F04 | P03 | C00 | D00 | `42` | `{"amount": "1"}` | `fact_missing_or_wrong` (amount) | yes |
| F05 | P03 | C00 | D00 | `42` | `{"amount": 1e999}` | `bad_request` | yes |
| F06 | P04 | C00 | D00 | `index` | `{}` | `policy_failed`, line 5 | yes |
| F07 | P04 | C00 | D00 | `get` | `{}` | `policy_failed`, line 7 | yes |
| F08 | P04 | C00 | D00 | `in` | `{}` | `policy_failed`, line 9 | yes |
| F09 | P04 | C00 | D00 | `absent` | `{}` | `policy_failed`, line 11 | yes |
| F10 | P04 | C00 | D00 | `change` | `{"organization": "other"}` | `policy_failed`, line 13 | yes |
| T01 | P05 | C01 | D01 | `undeclared` | `{}` | `policy_failed`, line 6 | yes |
| T02 | P05 | C01 | D01 | `get on data` | `{}` | `policy_failed`, line 8 | yes |
| T03 | P05 | C01 | D01 | `in on data` | `{}` | `policy_failed`, line 10 | yes |
| T04 | P05 | C01 | D01 | `text key` | `{}` | `policy_failed`, line 12 | yes |
| T05 | P05 | C01 | D01 | `short key` | `{}` | `policy_failed`, line 14 | yes |
| T06 | P05 | C01 | D01 | `number in key` | `{}` | `policy_failed`, line 16 | yes |
| T07 | P05 | C01 | D01 | `empty part` | `{}` | `policy_failed`, line 18 | yes |
| T08 | P05 | C01 | D01 | `no entry` | `{}` | `policy_failed`, line 20 | yes |
| T09 | P05 | C01 | D01 | `no fallback` | `{}` | output `null` | yes |
| T10 | P05 | C01 | D01 | `keys` | `{}` | `policy_failed`, line 24 | yes |
| T11 | P05 | C01 | D01 | `order` | `{}` | output `[["a","9"],["ab","7"],["acme","42"],["acme","43"]]` | yes |
| T12 | P05 | C01 | D01 | `size` | `{}` | output `[4,true]` | yes |
| T13 | P05 | C01 | D02 | `size` | `{}` | output `[0,false]` | yes |
| T14 | P05 | C01 | D01 | `change` | `{}` | `policy_failed`, line 30 | yes |
| T15 | P05 | C01 | D01 | `the table` | `{}` | `policy_failed`, line 4 | yes |
| T16 | P05 | C01 | D00 | `text key` | `{}` | `data_set_unavailable` | yes |
| T17 | P05 | C01 | D00 | `other` | `{}` | output `true` | yes |
| N01 | P06 | C03 | D04 | `42` | `{}` | output `[1000,1001,false,"raised",["max","note"]]` | yes |
| N02 | P06 | C03 | D04 | `43` | `{}` | output `[1.0,2.0,true,null,["max"]]` | yes |
| N03 | P06 | C03 | D04 | `44` | `{}` | output `[9007199254740993,9007199254740994,false,null,["max"]]` | yes |
| O01 | P07 | C00 | D00 | `echo` | `{"value": [1, 1.0, 1e21, -0.5, "é", null, {"b": [], "a": {}}]}` | output `[1,1.0,1e+21,-0.5,"é",null,{"a":{},"b":[]}]` | yes |
| O02 | P07 | C00 | D00 | `nothing` | `{}` | output `null` | yes |
| O03 | P07 | C00 | D00 | `tuple` | `{}` | output `[1,[2.0,"a"],{"b":1,"a":null}]` | yes |
| O04 | P07 | C00 | D00 | `number as name` | `{}` | `policy_failed`, line 3 | yes |
| O05 | P07 | C00 | D00 | `function` | `{}` | `policy_failed`, line 3 | yes |
| O06 | P07 | C00 | D00 | `range` | `{}` | `policy_failed`, line 3 | yes |
| O07 | P07 | C00 | D00 | `infinite` | `{}` | `policy_failed`, line 3 | yes |
| O08 | P07 | C00 | D00 | `half a character` | `{}` | `policy_failed`, line 3 | yes |
| O09 | P07 | C00 | D00 | `itself` | `{}` | `limit_reached` | yes |
| O10 | P07 | C00 | D00 | `one is not true` | `{}` | output `1` | yes |
| O11 | P07 | C00 | D00 | `other` | `{}` | `policy_failed`, line 3 | yes |
| O12 | P07 | C00 | D00 | `echo` | `{"value": [[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]}` | output `[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]` | yes |
| O13 | P07 | C00 | D00 | `echo` | `{"value": [[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]}` | `bad_request` | yes |
| O14 | P11 | C00 | D00 | `32` | `{}` | output `[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]` | yes |
| O15 | P11 | C00 | D00 | `33` | `{}` | `limit_reached` | yes |
| W01 | P08 | C00 | D00 | `loop` | `{}` | `limit_reached` | yes |
| W02 | P08 | C00 | D00 | `global` | `{}` | `policy_failed`, line 12 | yes |
| W03 | P08 | C00 | D00 | `recursion` | `{}` | `policy_failed`, line 5 | yes |
| W04 | P08 | C00 | D00 | `fail` | `{}` | `policy_failed`, line 16 | yes |
| W05 | P08 | C00 | D00 | `print` | `{}` | output `true` | yes |
| W06 | P08 | C00 | D00 | `zero` | `{}` | `policy_failed`, line 20 | yes |
| W07 | P09 | C04 | D01 | `root` | `{}` | output `true` | yes |
| W08 | P09 | C04 | D01 | `42` | `{}` | `data_set_unavailable` | yes |
| W09 | P10 | C00 | D00 | `42` | `{}` | output `[["a","b"],"É",2,["a","b"],"1-x","2.0",true]` | yes |
| H01a | H01 | C01 | D01 | `long text` | `{}` | `limit_reached` | no, needs guards |
| H01b | H01 | C01 | D01 | `all` | `{}` | `limit_reached` | no, needs guards |
| H01c | H01 | C01 | D01 | `shared` | `{}` | `limit_reached` | no, needs guards |
| H01d | H01 | C01 | D01 | `print shared` | `{}` | `limit_reached` | no, needs guards |
| H01e | H01 | C01 | D01 | `doubling` | `{}` | `limit_reached` | no, needs guards |
| H01f | H01 | C01 | D01 | `big number` | `{}` | `limit_reached` | no, needs guards |
| H01g | H01 | C01 | D01 | `replace` | `{}` | `limit_reached` | no, needs guards |
| H01h | H01 | C01 | D01 | `list as key` | `{}` | `policy_failed`, line 34 | no, needs guards |
| H01i | H01 | C01 | D01 | `dict of a table` | `{}` | `policy_failed`, line 36 | no, needs guards |

The time limit has no sample here, because its result depends on the machine. The tests of the engine check it with a very small `decision_time`.

## 15. The two example policies (FR-025)

Each one is a folder with three (3) files. The paths begin at the root of the repository `p2p-d`:

| Folder | What it shows |
|---|---|
| `examples/policies/organizations/` | One (1) policy keeps two (2) organizations apart. The same caller has other rights in each of them. |
| `examples/policies/services/` | The callers are services, not people. |

- `policy.star` is the policy file, and `contract.json` is its contract. `p2p check --policy policy.star --contract contract.json` accepts both.
- `data.json` has the form of `data` of a version in `p2p-d.openapi.yml`: for each data set a list of entries with `key` and `value`. It fits the contract.
- The files have exactly the bytes below, with one (1) line end after the last line.
- The tests of the engine check these files with the cases below. `pkg/guard/README.md` shows both policies and names the folders (`guard.md`, section 12).

### `examples/policies/organizations/`

`policy.star` has the same bytes as P01. SHA-256: `0186f8005fce590dffd9c7b8f8670f56aca588c02d26717bd17a5821c1bca150`

#### organizations_policy
```python
FACTS = {"organization": {"type": "text", "required": True}}
DATA = ["roles"]

def evaluate(input, data):
    key = (input.facts["organization"], input.caller)
    return "billing-admin" in data["roles"].get(key, [])
```
The organization is a part of the key. A role in one organization can thus never count in another one.

`contract.json`:

#### organizations_contract
```json
{
  "roles": {
    "description": "Who has which role. The organization is the ID from the billing system, and the user is the customer number.",
    "key": ["organization", "user"],
    "value": {"type": "list", "items": {"type": "text"}}
  }
}
```

`data.json`:

#### organizations_data
```json
{
  "roles": [
    {"key": ["acme", "42"], "value": ["billing-admin"]},
    {"key": ["acme", "43"], "value": ["viewer"]},
    {"key": ["beta", "42"], "value": ["viewer"]},
    {"key": ["beta", "7"], "value": ["billing-admin"]}
  ]
}
```

### `examples/policies/services/`

`policy.star` has the SHA-256 `1b88aee3bfea1d04f133bd862d266adf62d796c94ab05052de547bbbe00da912`.

#### services_policy
```python
FACTS = {"action": {"type": "text", "required": True}}
DATA = ["services"]

def evaluate(input, data):
    actions = data["services"].get((input.caller,), [])
    return input.facts["action"] in actions
```
The caller is the name of a service. The app takes it from the certificate or the signed token of the service, never from a field of the request. A service without an entry can do nothing.

`contract.json`:

#### services_contract
```json
{
  "services": {
    "description": "What each service can do with mail. The service is the name in its signed token.",
    "key": ["service"],
    "value": {"type": "list", "items": {"type": "text"}}
  }
}
```

`data.json`:

#### services_data
```json
{
  "services": [
    {"key": ["invoice-worker"], "value": ["send"]},
    {"key": ["archive-worker"], "value": ["read", "delete"]},
    {"key": ["old-worker"], "value": []}
  ]
}
```

### Cases of the examples

They have the form of the cases in section 14, and are in the same place as those.

| Case | File | Contract | Expected | Ran |
|---|---|---|---|---|
| E01 | organizations_policy | organizations_contract | loads | yes |
| E02 | services_policy | services_contract | loads | yes |

| Case | File | Contract | Data | Caller | Facts | Expected | Ran |
|---|---|---|---|---|---|---|---|
| E03 | organizations_policy | organizations_contract | organizations_data | `42` | `{"organization": "acme"}` | output `true` | yes |
| E04 | organizations_policy | organizations_contract | organizations_data | `42` | `{"organization": "beta"}` | output `false` | yes |
| E05 | organizations_policy | organizations_contract | organizations_data | `7` | `{"organization": "beta"}` | output `true` | yes |
| E06 | organizations_policy | organizations_contract | organizations_data | `7` | `{"organization": "acme"}` | output `false` | yes |
| E07 | organizations_policy | organizations_contract | organizations_data | `43` | `{"organization": "acme"}` | output `false` | yes |
| E08 | organizations_policy | organizations_contract | organizations_data | `42` | `{}` | `fact_missing_or_wrong` (organization) | yes |
| E09 | services_policy | services_contract | services_data | `invoice-worker` | `{"action": "send"}` | output `true` | yes |
| E10 | services_policy | services_contract | services_data | `invoice-worker` | `{"action": "delete"}` | output `false` | yes |
| E11 | services_policy | services_contract | services_data | `archive-worker` | `{"action": "delete"}` | output `true` | yes |
| E12 | services_policy | services_contract | services_data | `old-worker` | `{"action": "send"}` | output `false` | yes |
| E13 | services_policy | services_contract | services_data | `unknown-worker` | `{"action": "send"}` | output `false` | yes |
| E14 | services_policy | services_contract | services_data | `invoice-worker` | `{}` | `fact_missing_or_wrong` (action) | yes |
