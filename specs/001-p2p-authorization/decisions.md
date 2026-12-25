# Decisions behind the p2p specification

This file explains why [spec.md](spec.md) says what it says. It also keeps the technical findings that the specification leaves out, so that planning can start from them. `/speckit-plan` writes its own `research.md`, which is why this file has a different name.

The findings come from 24 research reports written on 2026-12-21. Second readers checked 276 of their claims against the sources and corrected the ones that were wrong. Three more reports followed on 2026-12-22, about classes of access, cryptography and earlier systems. For these, every quote and every source used below was checked against the original page. Nine reviewers then checked two drafts of the specification, each from a different side, and two agents attacked the way data is stored. Four agents then tried to get around the text. After the project owner's answers of 2026-12-22, one more attacked the new delivery through storage. When the project owner then asked for versions of policies, eight agents attacked that idea and three others tried to refute what they had found. Three fresh reviewers then read the finished text, and a fourth read the last repairs. When the project owner decided that a lock reads only its own data and proposed classes of access for apps, three more agents attacked that change, and two fresh readers read everything again. Then the project owner asked for far fewer operations, and the design was cut down. After that the project owner went through the interface of p2p-m call by call, and more reviewers attacked the new rules on paper. All of this is described under [Attacks on the text](#attacks-on-the-text). The specification was changed each time to fix what they found. OPA always means version 1.23.3.

## What the project owner decided

These decisions are settled. Everything else in this document follows from them, or is our own choice.

**What p2p is**

- p2p does the same work as OPA: decisions close to each app, and policies that only read. It need not copy OPA one to one.
- An app is the protected side. It chooses its locks, and its code fixes which lock it asks. The question states the caller, and p2p returns the output of the policy unchanged.
- A decision depends only on the question and the bundle. Nothing is looked up elsewhere.
- p2p gives data no meaning. An entry can be about anything, not only about users.
- p2p-d can be slower than OPA in one (1) case: a policy with a long list of rules. Starlark runs them one after the other, and is easier to read.
- p2p does not defend against somebody who controls its own machines. What a policy says is the matter of whoever wrote it.

**Apps, locks, and access**

- There are exactly two (2) levels of authority: the teams with their own apps and locks, and the team that runs p2p with the master key. That team can repair everything.
- Every app proves itself with a secret. An app has one (1) secret for life, and p2p-m shows it once. A lost secret means a new app.
- Creating an app needs no approval. An app owns the locks that it creates, and can use them at once. For every other lock it needs the approval of an owner. The master key can create locks too.
- A lock has no secret. The app that creates it owns it.
- An owner decides what each app can do with a lock. There are five (5) levels: none, `use`, `read`, `read_write`, and `owner`. `read` covers the policy and the data. `read_write` covers changes to the data, but never to the policy.
- An app with `use` can find out who gets in when it asks many questions. This is an accepted risk.
- A pipeline uses a publish pass, which can only publish. There is no level for an app that knows who gets in, but not how.
- Only the master key lists all apps. The secret of an app lists only this app. One (1) list shows the pending requests of all locks that somebody can approve.

**Policies and data**

- A lock has one (1) policy with numbered versions. An app names the version in every question. p2p never picks one, and never moves an app to another one.
- A lock can also have a current version. Its owner or the master key switches it, and only apps that ask for `current` follow (FR-064).
- Every version has a contract for its data. p2p refuses data that does not match. A version only ever meets its own data, and a lock only reads its own data.
- A published policy never changes, not even to repair it. The repair is a new version. Entries can change in place, in one (1) version or in several.
- Deleting a version removes its data too. A question for it gets the status 404.
- A new lock has no policy yet, and its status says so (FR-031).
- A policy is one (1) Starlark file without imports, for now (FR-009). It travels as a real file in a form (FR-035).
- Built-in policies never change. The first one is `caller_listed/1` (FR-061).
- Every app can browse all shared policies. A shared policy has no versions and never changes. A lock behaves as if it had its own copy, but equal files are stored once (FR-060, FR-063).
- Nothing limits how often or how much somebody publishes. What p2p holds at one time still has limits, and the team that runs p2p can change them.

**How the system runs**

- Bundles travel through R2 or S3. A node looks there again and again, checks every part, and ends up with exactly what is there.
- A node that is cut off answers from its last bundle without a time limit.
- A node with a full disk goes on answering, as OPA does, and its health check is degraded.
- Every node has a config file. It starts with how often the node looks for a bundle, and where (FR-058).
- In memory, a data set is one (1) compact block. See [The form in memory](#the-form-in-memory).
- Nothing runs in the background. A scheduler in the container calls the periodic work over a port of the program (FR-065).
- p2p-m keeps its state in Postgres, so that several p2p-m can run at the same time. The tables are normal ones, and a person can repair them with SQL. See [p2p-m on Postgres](#p2p-m-on-postgres).
- A bundle goes into the storage at intervals, or when someone asks for it over the API. Every storage that speaks S3 in the usual way must work.
- About 100 requests each second are enough for p2p-m.

**The form of the APIs**

- There are few operations. p2p-d only decides, reports its health, and dumps or loads its bundle. See [The two APIs](#the-two-apis).
- Credentials go only into the header. Answers have state codes such as `dev/p-p2pd-0001-200-01` (FR-059), and deletions need no confirmation.
- Metadata is a list of pairs with one (1) level. One (1) request sets or removes one (1) pair.
- There are no metrics apart from the few counts in the health check, and p2p-m has no call that lists changes. They go into a log (FR-048).

**The documents**

- The specification consists of short nested bullets, and whoever changes it keeps that style. In it, an app sends p2p-d a question, and people send p2p-m a request.
- The plan and the tasks are made for several agents at the same time. See [Splitting the work](#splitting-the-work).

## Decisions we made

### Building blocks

**The data lives in the lock, in each of its versions.** Earlier drafts kept shared data in a lock made only for that, or gave data a secret of its own. The project owner's picture is simpler than both. A small team needs only one secret before its first check works, the one of its app.

**A data pass protects the secret of an app.** The program that updates the data runs all day, so its credential is the one most likely to leak. It belongs to an app, and uses a pass that is made from that app's secret. The pass can only find locks, show a policy, and read and change data, and only at locks whose owners gave this app that access. It shows the policy because a program that writes data needs the contract. It cannot create locks, approve anything, or publish or delete a policy, even if its app owns the lock (FR-041). Earlier drafts made the pass from a secret of the lock, for one data set. p2p-m could then not tell two programs apart, and stopping one of them meant new passes for all the others. We also looked at one pass for each app and lock. A program that looks after 50 locks would then need 50 passes, all kept in the same place. The price of a single pass is that a leaked one reaches every lock where its app has access. A pass also ends only with its app. So a leak costs the whole app, and a new approval at every lock. A program that keeps data up to date should therefore be an app of its own, so that deleting it closes no protected block. Whoever changes entries can let people in. If an app may write into many locks, its secret and its data pass need almost as much care as the master key. Anything that such a program must not change belongs in the policy file.

**A publish pass lets a pipeline publish, and nothing else.** A pipeline that publishes policies would otherwise hold the secret of an owner. Whoever steals that secret can let anyone in and delete the lock. A stolen publish pass can only add versions, at locks that its app owns. It cannot change a version that is in use, switch the current version, read, share or delete anything (FR-062). Some harm remains. A thief can fill the space of the owner. Together with an app that has `use`, a thief can also read the data of the newest version, with a policy that returns it. The pass ends only with its app, so a pipeline should have an app of its own, as a second owner of the locks.

**A lock reads only its own data.** Earlier drafts let the policy of one lock read a data set of another. The other lock's owner approved it, the policy named the lock, the version and the data set, and the node found all of it in the bundle. The project owner decided against this. It fits "never mix and match", a whole kind of approval disappears, and nobody has to ask which other locks a deletion would stop. The price is that data which many locks need has to reach each of them, and the specification names three ways. The apps can share one lock. An app can use the lock with the shared data first and send its answer to the second lock as a required fact, so that an app which forgets this gets no decision. Or the program that knows the data writes it into every lock. That third way fits only small data sets, because every copy counts in the bundle: 50 copies of a 5 MB data set would fill it. And if the program misses one lock when someone leaves, that person still gets in there. We also rejected that the policy of one lock runs the policy of another, because one question could then run several policies, with loops and shared limits.

**A policy is part of a version of its lock.** One lock has one policy, with numbered versions. If several locks followed one policy that can change, whoever edited it would change locks they do not own. Locks can use the same text, but none of them depends on another one. How that works is under [Policies that many locks use](#policies-that-many-locks-use). Teams that need the same rule can also share one lock, which finds each team's settings by the ID of the app that asks. One team then manages the data of the others, so a lock for each team is usually better.

**The master key never reaches a node.** It exists only in p2p-m, so someone who takes over a node learns nothing about it.

**p2p gives data no meaning.** It checks only that entries have the shape that their contract describes. A key is a list of texts, not one joined text, because "a/b" and "c" joined with a slash equals "a" and "b/c", and the wrong caller could get in.

**Every version has a contract for its data.** The project owner proposed this and asked us to challenge it. The idea holds, because data of the wrong shape can open a lock without any error. We ran these in plain Starlark:

| What is stored | What the policy asks | Answer |
|---|---|---|
| `{"admin": false}` instead of a list of roles | Is `"admin"` in it? | yes |
| `"not-an-admin"` instead of a list of roles | Is `"admin"` in it? | yes |
| The text `"false"` instead of false | Is it true? | yes |
| The numbers 42 and 43 as blocked callers | Is caller `"42"` in the list? | no |
| `{"blokced": true}`, with a misspelled field | Is the caller blocked, and if nothing is stored, assume not? | no |

A contract that declares the right types refuses all five when the data is published, and a decision does not get slower. OPA can use schemas to find mistakes in a policy while someone writes it ([schemas](https://github.com/open-policy-agent/opa/blob/v1.23.3/docs/docs/policy-language.md?plain=1#L3140-L3144)), and a policy can check a value itself with a built-in function ([builtins.go](https://github.com/open-policy-agent/opa/blob/v1.23.3/v1/ast/builtins.go#L3156)). We found nothing in OPA that checks data against a schema when a bundle is loaded.

The challenge led to these choices:

- **A contract checks the shape, not the truth.** An empty export matches every contract, and so does a customer number from the wrong system. The rule against emptied data sets therefore stays (FR-043).
- **It does not check the policy.** A policy that misspells a field and has a fallback value still opens.
- **A contract never changes.** A policy that was written for one shape would misread another. An earlier draft let owners add fields that are not required. With versions, that is no longer needed: a new field or another shape goes into a new version, and the old one keeps its data as it is.
- **An old version does not know what a new one checks.** If version 2 adds the field `suspended`, version 1 goes on letting that person in. The owner has to remove the person from version 1 as well, or delete version 1.
- **No shape accepts anything, and there are no patterns or ranges.** With the first, many contracts would say nothing. With the second, a contract would become another policy language. More shapes can be added later, but none can be taken away.
- **Facts stay declared in the policy.** p2p-d already checks their types in every question.

**Policies are ordinary Starlark.** An earlier draft made a policy fail on mistakes such as using the text "false" as a condition. The project owner decided that such mistakes are the author's. They reach only the version that the policy belongs to, and the limits still protect everyone else. The documentation lists the mistakes instead.

### Versions

**A lock has versions, and an app names one.** The project owner asked for this. Otherwise the decisions of an app can change although nobody touched its code. And a policy that needs a new fact would close the blocks of every app that does not send it yet. We found nothing in OPA that lets an app ask for a version. A team there can load two versions under different names.

**A published policy never changes, not even to repair it.** We had suggested that an owner could repair a policy inside its version. The project owner decided against it, because a mistake in a policy is its owner's problem. This is the price: if version 4 lets the wrong people in and 30 apps name it, they get in until version 4 is deleted. After that, nobody gets in at those apps until their teams move to another version. The master key cannot shorten this.

**Each version has its own data.** We had suggested that versions share a data set of the same shape, so that one removal counts for all of them. The project owner's rule is simpler, and no version can break another one. The price is that someone who loses access has to be removed from every version in use. One request can do that for all versions with the same contract, and p2p-m names every other version of the lock that has data.

**The version decides which data is used, not the app.** The project owner first wanted the caller to name the data too, and later decided that a version only ever meets its own data. So whoever names a version has already chosen its data.

**p2p-m numbers the versions.** It counts from 1 up and never gives a number again (FR-035). In an earlier draft the owner picked the numbers, and any higher number was valid. A stolen pass, or a date used as a number, could then use up the largest number for ever. The owner also had to handle an error for every refused number. Both are gone. The price is that staging and production can have different numbers for the same policy. Owners picked the numbers to avoid exactly this. But the ID of a lock differs between two installations anyway, so both belong in the settings of the app. The team takes the number from the answer to its publication and only then names it in its code, which is the safe order in any case.

**Publishing the same policy again changes nothing.** An answer can get lost, and a pipeline runs many times. So p2p-m compares a publication with the newest version. If the source and the description are the same, no new version appears. For a policy of the team's own, the file must be the same byte for byte and the contract the same as JSON. Otherwise a contract that was only formatted in another way would make a new version. p2p-m checks this before it looks up the source, so a repeated run also works after someone deleted the shared policy. Only the newest version counts. A pipeline that still sends the policy of a deleted version can therefore publish it again, under a new number that no code names yet.

**A new version can copy data only from the newest version.** Earlier drafts let the owner name the version to copy from. A pipeline with a fixed number would then bring back people who were removed later, and a stolen publish pass could pick old data on purpose. p2p-m copies only filled data sets whose contract is exactly the same, including its words, because only the words say what a key means. If the newest version has another contract or no data, the data set stays unfilled and the block stays closed. The price is that correcting one word in a contract means filling that data set again. A newest version that no app uses can also hold old data, so its owner should delete it first.

**There is no pause.** Earlier drafts let teams disable apps, locks and versions, and enable them again. The project owner had not asked for that. It needed six operations, several kinds of error, and rules about who may undo what. What remains is what the project owner described: deleting a version stops it, and its data goes with it. Ending the access of an app, or deleting the app, stops the app. The price is that nobody can stop a version for an hour and then go on with the same entries. Whoever wants a way back reads the policy and the entries before the deletion. Only the apps that ask for the current version can be stopped for a while. The owner says that no version is current, and later switches back (FR-064). FR-042 was about disabling, and its number stays free.

**The number of a deleted version never comes back.** In an earlier draft it could come back with exactly the same policy and contract. But old code that still names a deleted number must never get answers again without its team, and somebody may have deleted that policy on purpose because it was faulty. The price is high after a deletion by mistake. The owner publishes the policy again and fills its data, and every app that named the old number needs the new one in its code.

**Nobody can say for sure who uses a version.** An app names it only when it asks a node, and p2p-m has no contact with nodes. An owner sees which apps have access to the lock. Only the decision records show which of them really asked for that version. Earlier, p2p-m named all these apps before a deletion and wanted a confirmation. That is gone, together with every other confirmation of a deletion. p2p-m now protects only the current version from deletion (FR-064). We left out a list of versions for each app that nodes would enforce. An app that goes back to earlier code would then stay closed until someone changes the list.

**An approval covers every version of a lock.** Otherwise an app's team would have to wait for the lock's owner before each move, although the project owner leaves that choice to the app's team. The price is that an app which was approved with version 5 in mind can also use version 1, which may say more. An owner who wants to keep the two apart uses two locks.

**The owner of a lock can switch the current version, and each app chooses whether to follow.** The project owner missed a call that controls which version a lock uses. A switch for every app would have undone an earlier decision, because one call would then change apps whose code nobody touched. So an app either names a number, and no switch reaches it, or it asks for `current`. A rollout or a way back then needs no new code in the apps that follow. This is the price: one mistake of the owner, or one stolen secret of an owner, changes all of these apps at once. An app that forgets the version gets an error, so nobody follows without knowing it.

**A new version is never current by itself.** This is the difference to "latest". Its data is often still missing right after the publication, and a stolen publish pass would otherwise change what apps get. p2p-m refuses to switch to a version with unfilled data, and refuses to delete the current version. Saying that no version is current is allowed, because a lock with a single faulty version must be easy to stop.

**During a switch, two nodes can use different versions.** They follow when they pull the next bundle, by default within about five seconds. An app that asks two nodes in this time can get two different answers. The answer names the version that decided.

**There is no fixed number of versions a lock can have.** The limits on space already protect the nodes, and a fixed number could stand in the way of an urgent new version.

### Policies that many locks use

The project owner asked how a policy can be used again if it belongs to one lock, for example when a team wants the same policy with other data, and told us not to agree too quickly.

**Only the text of a policy is used again, never its data.** Two teams with the same rule need two locks, because the lock holds the data, the owners and the access. In one shared lock, one team would manage the list of the other. A single team with many groups, such as organizations, needs only one lock. The group is then a fact and the first part of the key. So only the policy file and its contract are needed more than once, and a text has no state. State becomes hard to track only when a shared thing can change or disappear.

**A few policies come with p2p, and they never change.** The project owner proposed them for simple cases, such as a service that may call another one. The first is `caller_listed/1`, which returns what is stored for the caller, or false if nothing is stored (FR-061). An entry with the value false therefore keeps the caller out. A policy that only looks whether the caller is in the list would let this caller in. We ran it with the real Starlark interpreter: only a caller listed with true got in. One with another spelling, an extra space or an empty text stayed out. The price is that a mistake in a built-in policy cannot be repaired in place. The corrected one gets a new name, every owner publishes it, and every app names the new version or an owner switches to it. So there should be few of them, and only very small ones. A built-in policy checks only a name. The app still has to prove first that the caller really is this service.

**A shared policy is not a live link.** The project owner first described a layer in which an app shares policies and can change them at any time, with a warning that one must trust this team. We objected, because a live link breaks the project owner's own rule that a version only ever meets its own data. This is what could happen:

- The sharing team changes the code. Decisions change at every lock that follows it, although neither its owner nor its apps did anything.
- The team changes the contract. The data in every lock no longer fits.
- The team adds a required fact. Every app gets an error.
- The team deletes the policy, or someone deletes its app. Every lock stops, or nobody can ever delete a shared policy, or it stays without an owner.
- Someone steals the secret of the team. This person opens every lock that follows the policy.
- Nobody can say later which code decided, although the version number is the same.

A warning asks for trust in a team today. It does not cover later changes or a stolen secret. GitHub gives the same warning about actions that are named by a tag: use them ["only if you trust the creator"](https://docs.github.com/en/actions/reference/security/secure-use). In March 2025, attackers moved existing tags of `tj-actions/changed-files` to malicious code, and [over 23,000 repositories used it](https://github.com/advisories/GHSA-mrrh-fwg8-r2c3).

**A lock that takes a shared policy behaves as if it had its own copy.** The policy becomes the next version of the lock, with its own number and its own data, and all six cases go away (FR-060). There are good arguments for a link too. AWS recommends [shared policies over policies that belong to one identity](https://docs.aws.amazon.com/IAM/latest/UserGuide/access_policies-choosing-managed-or-inline.html), because one change then reaches everyone. It names a strict one-to-one relation as the case for the other kind. Amazon Verified Permissions also passes a change of a template on to every policy made from it. p2p cannot have this advantage, because a version never changes. Without it, a link gives the same answers as a copy and only adds questions, such as who still uses a policy before someone deletes it. OPA Gatekeeper divides the matter in a similar way. A template holds the code and the shape of the parameters, and [each constraint adds its own values](https://open-policy-agent.github.io/gatekeeper/website/docs/howto/). This is the price: a correction reaches a lock only when its owner takes it.

**A shared policy has no versions.** The versions belong to the lock. A shared policy with versions of its own would mix up two kinds of numbers. A better policy is a new shared policy with a new ID, and the old one stays as it is. A lock can keep its data only where the contract is exactly the same.

**Equal policy files are stored once.** The project owner did not want the same text again in every lock. So each version points to its file by the SHA-256 of the file, and so does each shared policy. A thousand locks with one policy need one file in p2p-m, in the storage and on the disk of a node, and one compiled program in its memory (FR-063). The pointer goes to the content and never to the shared policy. That is why the lock still behaves as if it had a copy: the content behind a SHA-256 cannot change, and it stays as long as anything uses it. Two teams that send the same file by chance share it too. Data is never stored this way, because it belongs to one version. There are two prices. The file of a deleted version disappears only when no other version and no shared policy has the same one (FR-037). And the document that a node dumps repeats the file for each version, because people read and edit it. A node that loads such a document keeps equal files once.

**Deleting a shared policy changes no lock.** The project owner's picture was that nobody can delete it while someone uses it. That rule is not needed, because the locks do not depend on it. It would also do harm. One forgotten lock would block the deletion for ever, even of a faulty policy, and the sharing team would have to see the locks of others. The price is that a version with a mistake goes on deciding. The sharing team cannot see who took its policy. Only the master key finds every lock that has it. A version therefore remembers the shared policy and the app that shared it, also after both are gone. Otherwise nobody could find the policies of a hostile app that was deleted first.

**Every app can find and read all shared policies.** We had proposed that an app sees only its own and gets the ID of another one from its team, because anyone who can reach p2p-m can create an app. The project owner decided otherwise. The price is that anyone can offer a policy with a back door, under a name that imitates another team. Three things help. The file can be read before a lock takes it, it can never change afterwards, and the ID shows which app shared it. The sharing team gets no access to the locks. But a hostile policy can return all data of its version, so an app of that team with `use` would be enough to read it. Neither a data pass nor a publish pass can share. A stolen one could otherwise put a harmful policy into the library in the name of a real team.

**In the locks, only the owner chooses what comes next.** The project owner's picture was that the owner of a lock cannot change the policy. This holds for every version, whoever wrote it. The owner can still publish something else as the next version, either another shared policy or code of the team's own.

### Apps, locks and secrets

**The master key never makes a new secret for an app that exists.** Earlier drafts let it replace a lost one, so whoever could talk the team that runs p2p into that would have taken over an app. The price is that a lost secret means a new app: a new app pass, and a new approval at every lock. The locks themselves are not lost. The master key can make the new app an owner of them, and nothing has to be published again. This relaxes the project owner's first answer, that a lost secret means a new lock, and the project owner agreed. It leaves one way to deceive the team that runs p2p. The request "make my new app the owner of this lock" proves nothing, and neither does "we lost the secret, please delete our app", because IDs are not secret. That team has to check over a contact that does not come from p2p-m.

**An app has one secret for life.** Only the deletion of the app ends it (FR-044). Earlier drafts allowed two secrets at a time, so that a team could replace one without downtime or keep a spare. That needed operations to make and end secrets, an ID for each of them, an error for a third one, and a long order of steps after a theft. The project owner asked why any of this exists, and decided that a lost or leaked secret is the problem of its team. The price is that a leak costs the whole app, with every approval it had. A team can prepare for this with a second app that only owns its locks. If the secret of the running app leaks, the locks still have an owner, and the thief cannot change the rules that guard the app.

**The lock and the version are fixed in the calling code.** If a request could choose them, its sender would choose one that says yes.

**An app owns a lock, and a lock has no secret.** The project owner first asked for a secret for each lock and each app, and later asked what the one of the lock is for. Ownership is now the highest level of access, and the app that creates a lock has it at once (FR-031). A team then keeps one secret in place of two. Ownership can also move to another app, and nobody has to pass on a secret for that. The secret of a lock had two good points, and both remain. Someone who can deploy an app should not be able to rewrite the rules that guard it. A second app that only owns the locks does the same. And a lock outlives the app that created it, because it stays with its data when that app is deleted. The price is that a team which uses only one app has no such separation: whoever steals its secret can also change the lock.

**A lock can have several owners, and all of them are equal.** A team can then lose one app without losing the lock. An owner can lower or end the access of another owner, but never its own. Otherwise a script that cleans up, or one that only asks for `use`, could give a lock away without a word. If the last owner goes, only the master key can manage the lock, and the nodes go on answering. The price is that the app of a thief who became an owner is as strong as the real one. The access also stays if the app that gave it is deleted.

**An app sends nodes an app pass, never its secret.** If nodes saw the secret, one compromised node could act in p2p-m as every app that used it. Signed short-lived tokens would also prevent this, but they need a signing library in every language, accurate clocks, and a way to renew them during an outage. A stolen pass can be used on other nodes until someone deletes the app. That reveals answers but opens nothing.

**An app sees only the locks that it can use, or where its request waits.** Earlier drafts let every app list all locks, because an app cannot decide whether a lock suits it without finding it first. But anyone who can reach p2p-m can create an app, so that list was open to everybody. For every other ID the app now gets the same refusal, whether or not the lock exists. The price is that a team gets the ID of a lock from the team that owns it, and not from p2p-m. That is also the safer way, because names and metadata can imitate a team. An app that waits sees the name, the description and the metadata of the lock. With `use` it also sees the versions and the facts that they need, and only from `read` up the policy and the data (FR-032). Descriptions and metadata must therefore not contain secrets.

**Anyone who can reach p2p-m can create an app.** Nobody has to approve it, because a new app can use only the locks that it creates itself. The owner of any other lock decides for that lock. The number of apps is limited, because a script that creates an app in every run, and never deletes one, would otherwise fill the bundle. One risk remains. Every policy runs on every node, and Starlark cannot fully cap the memory a policy uses. So anyone who can reach p2p-m may be able to stop every node with a deliberately harmful policy. That is an outage, because a stopped node keeps blocks closed. They could also read every shared policy with the name of its app and pose as another team, as in the first two [attacks](#attacks-on-the-text). p2p-m should therefore be reachable only from the company's own network.

**Apps create locks, and so does the master key.** The project owner added the second way. A lock that is made with the master key has no owner at first, and no app can use it. The master key then makes an app the owner, so later changes and approvals do not need the master key. As long as such a lock has no owner, it has limits of its own, so that the data of one team cannot stop another team.

**Apps, locks and versions can be deleted, and nobody can undo it.** Earlier drafts kept apps and locks for ever, because little seemed to be gained and undoing a deletion could have brought back old secrets, approvals and entries. Versions could be deleted from the start, because they pile up. Now the deletion of an app is the only way to stop its secret and its passes, so it has to exist. The old danger is gone too: there is no undo, and an ID never comes back. The locks that a deleted app owned stay with their data, because other apps may use them. Its shared policies go.

**A deletion needs no confirmation.** The project owner found the confirmation for apps weird, and locks and versions now follow the same rule. The price is that one wrong request closes blocks for good, or until the apps name a new version. Two small guards remain. A deletion refuses a query and a body. The call that removes one pair of the metadata has almost the same address, and someone will try to remove a pair with a deletion. And nobody can delete the current version of a lock (FR-064). A confirmation is left in one case only, a replacement that would empty a data set or remove more than half of it (FR-043). There a program with an empty source would otherwise lock everybody out.

**Limits apply to each app and to the whole bundle, not to each lock.** One lock may hold a large data set that many apps need. A lock counts in full for every app that owns it, because owners are equal and ownership can move. p2p-m therefore refuses to make an app an owner if the app would go over its limits. Every version counts in full, even if it holds the same entries as another one. Otherwise removing an entry from only one of them would look like growth and could be refused. A version also counts in full if its policy file is [stored only once](#policies-that-many-locks-use). Otherwise the count of one team would change when another team deletes something. Only the limit on the whole bundle counts what p2p really stores. Entries that another app writes count for the owners of the lock, so an owner should give write access with care. Shared policies have a small limit of their own for each app (FR-030). The limit on the whole bundle is what protects the nodes, because every node holds all of it. No limit stops a change that makes the bundle smaller or takes access away. Earlier drafts also kept the last 5% free for small changes, so that a full list of blocked callers could still grow. That rule is gone. In such a case the owner first removes something else, or the team that runs p2p adds the entry with the master key, which only the limit on the whole bundle can stop.

**Nothing limits how often someone publishes, or how much in any period of time.** An earlier draft had such a limit for each minute. The project owner removed it, because whoever runs p2p can judge what is sensible. The limits on space stay, for another reason: without them, one leaked pass could fill the memory of every node. With the default limits, five apps that use all of their space fill the whole bundle. Nobody can then add an entry, not even with the master key, until someone deletes something or raises the limit. In November 2025 a file at Cloudflare grew to twice its size, went to every machine, and [stopped the software that read it](https://blog.cloudflare.com/18-november-2025-outage/). The team that runs p2p can set each of these limits as high as it likes. The price of having no limit for each minute is that one busy app can delay the changes of others, so SC-005 names the load up to which its times must hold.

**The owner of a lock decides what each app can do with it.** The project owner proposed two classes for approved apps, read, and read and write. Most apps only need an answer and should not see who is on a list. So there are five levels: none, `use`, `read`, `read_write` and `owner`. Each includes the one before it (FR-033). The second one was called "ask" at first, but that also sounded like asking for access. `read` shows the policy together with the data, because a program that writes data needs the contract, and because an app that sees the data and the answers can work out most of the policy anyway. `read_write` never covers the policy. Programs change data every day, but a policy is code that the owner answers for. Whoever can publish a version decides what the lock decides, and that is what makes someone an owner. Others keep these apart too. AWS separates [managing a key from using it](https://docs.aws.amazon.com/kms/latest/developerguide/key-policy-default.html), OpenFGA has [one right for the data and another for the model](https://openfga.dev/docs/getting-started/setup-openfga/access-control), and in PostgreSQL the right to change a table's definition [cannot be granted at all](https://www.postgresql.org/docs/current/sql-grant.html). GitHub had only one class for deploy keys and [added read-only keys later](https://github.blog/news-insights/product-news/read-only-deploy-keys/). What the levels leave out is access to a single data set. If the project owner wants to revisit them, that is the first thing to add.

**The levels are a ladder, and not a free mix of rights.** We looked at rights that an owner could combine, and dropped them, because some mixes promise a secrecy that does not hold. An app that can publish and also gets answers can read all data, with a policy that returns it. For the same reason no level shows the data but hides the policy. A reviewer who should see the policy but not the data needs no level either, because the owner can send the file.

**`use` can reveal who gets in, and the project owner accepted this.** An app names the caller itself, so it can try every ID that it knows or can guess. Time does not protect: the test server answered about [174,000 questions a second](#what-we-measured), so a million tries take about six seconds. A policy that returns more than true or false can also hand out its data directly. Such an app never sees the policy or the stored entries, only answers. What helps is that only an owner or the master key gives `use`, that IDs can be hard to guess, and that the decision records show such a scan to the team that runs p2p. An owner should give `use` only to an app that may know every answer of the lock. There is no limit on the number of questions. The picture also depends on who runs the nodes, because every node holds everything. A team that runs a node of its own can read every lock.

**More access needs both sides, and less access needs only one.** The app asks, and the owner gives what it asked for or less. This follows the project owner, who said that apps decide whether they associate with a lock and that the owner approves. An app can only ask for more, so a repeated request never lowers what it has. Every answer ends the request. If two owners answer the same request, the first answer counts, and the second owner can then only lower the access. A late approval therefore cannot undo what a colleague has just taken away. In an earlier draft, the owner had to name the access that the app has now for this purpose. The project owner asked what that is for, and these rules do the same without it. Taking access away must never fail for such a reason. So an owner can lower or end the access of another app at any time, and an app can end its own, unless it is an owner. The master key can act for both sides at once, because it stands above them.

**One list shows the pending requests of all locks.** The project owner missed it. It does not hang below a single lock, because an owner with several locks wants to see in one call everything that waits. The team that runs p2p needs it too, because only the master key can answer for a lock without an owner. The list shows the ID and the name of the app and its reason. Names can repeat, so only the ID counts.

**Only an owner and the master key can give access.** An app with write access can change every entry, but it cannot let another app in or raise its own access. Otherwise an owner could never be sure to have taken access away. A paper from 1993 on a very similar design [gives the same reason](https://cgi.cse.unsw.edu.au/~reports/papers/9303.pdf).

**p2p-m looks rights up in a table and does not build them from cryptography.** The project owner asked whether cryptography could do this. It can, and the idea is called cryptographic access control. The data is encrypted, readers hold the key that decrypts it, writers also hold a key that signs it, and the owner hands these keys out. [SiRiUS](https://www.ndss-symposium.org/wp-content/uploads/2017/09/SiRiUS-Securing-Remote-Untrusted-Storage-Eu-Jin-Goh.pdf) did this in 2003 for files on a server that nobody trusts, and that is what it is good for. p2p-m is different. It has to read every entry to check it, and every request passes through it. In that situation a server that checks each request ["would obviate the need for any cryptography beyond authenticated symmetric key encryption"](https://arxiv.org/pdf/1602.09069), as a study of such systems from 2016 puts it. Taking access away is then one changed row. With keys, someone would have to encrypt the data again and give new keys to everyone who stays. Rights that are built from a secret of the lock would be worse still: the master key could not give access without that secret, one app could not be removed alone, and the log of changes could not name the app. Cryptography stays where p2p needs it: random secrets of which p2p-m keeps only a digest, passes made from them, signed bundles, and encrypted connections.

### Decisions on a node

**A policy is one file and imports nothing.** The project owner decided this for now. A published policy then really never changes: with an import, someone could change the answers of a version by changing another file. A node also needs no order in which it loads files, and it can recognise equal policies by the SHA-256 of one text. The price is that a helper function which several policies need is copied into each of them, and a mistake in it has to be repaired in each. Imports can be added later without breaking any policy, but they could not be taken away again. The extra modules of starlark-go, such as `json` and `math`, stay out too. They need no import, but they are not part of the Starlark language.

**The guard opens only on exactly `true`.** An object never opens it, even one with `allow: true`. If it did, a policy that later added a condition, such as a spending limit, would have that condition silently ignored by older apps.

**"Denied" means only that the policy said `false`.** Everything else is "no decision" with a reason. A broken policy or a missing approval then looks like the fault it is, and not like an ordinary refusal.

**The app vouches for the caller.** The project owner's example takes the user's ID from the HTTP input. The specification narrows this: the ID must come from a login the app has checked, such as a session or a signed token, because anyone can put another person's ID in an ordinary request field. p2p-d cannot tell a true user ID from a false one. Checking login tokens on the node was left out: it needs a register of login systems and key updates, and the app has to check the login anyway.

**The policy checks which organization a caller belongs to, not the node.** p2p does not know what an organization is. The cost is that a policy that forgets the check lets people through. The documentation therefore needs a tested example of two organizations.

**A fact that the policy does not declare is hidden, not refused.** Otherwise an app that is moving from one version to another could not send both the same facts. The exception is a question in which a declared fact is missing too, because that looks like a misspelled name.

**Long lists of rules may be slower than in OPA.** Rego considers all rules at once, and OPA keeps an index of them. Starlark runs from top to bottom, which the project owner finds easier to read. An author who needs speed there writes the list as a table.

**The Go package keeps no cache of decisions.** A cached "yes" would outlive a removed role.

**Decision records leave out the values of facts.** They already contain caller IDs, which is personal data. Values can be added later for facts a lock's owner marks as safe.

**The health check is the only place for counts.** The project owner wants only basic facts there: how many locks, how many questions decided and refused, and how many records got lost. The price is that a monitoring system such as Prometheus cannot read them directly, because it expects a text format of its own. It needs a small translator, or it watches only the state of the node. There are no timings either. Every decision record has the duration of its decision, so a tool that reads the records can work them out.

**A node reads its config file once, and the files with secrets again and again.** The config file says whose bundles the node trusts. If a running node followed every change of that file, one mistake would reach all nodes in the same second. With a restart, a mistake that keeps a node from starting stops at the first one. A wrong place for the bundle does not. The node goes on with its saved bundle, and only says that it is degraded. So the team looks at the health check of the first node before it restarts the next one. Secrets are different, because certificates and storage keys are replaced all the time, often by a program. So they stay in files of their own, and the config file can lie in a repository.

**A config file that lacks a needed setting must stop the node.** A template that breaks off in the middle leaves a file without the place of the bundle, or without the key that checks its signature. Such a node would start, wait for a bundle forever, and say so only in its health check. For the same reason, a node without storage says so in words, with `standalone: true`. A missing storage key or admin secret does not stop a node that has a saved bundle. Otherwise one faulty rollout would stop every node that restarts, although each of them could still answer. The certificate is different. Without it and its private key, no app can check that it reached the right node, so the node refuses to start. A node that already runs keeps the storage key and the certificate that worked last.

**An app learns when the policy did not see one of its facts.** The answer says so in its message. Otherwise a developer who sends an organization to a policy that only looks at the caller would believe that the organization counts.

**No copy of OPA's API.** In OPA, asking for a policy that does not exist is a success with no result. Keeping OPA's paths would promise that behaviour too.

### Data and delivery

**One number for the whole bundle, with changes accepted version by version.** A single number makes "older" easy to recognise. Judging each version of a lock separately stops one team's faulty policy from holding back another team's removals.

**A version that a node cannot load gives no decision.** The lock's other versions and every other change are not affected. p2p-m tests every policy before it accepts it, so this should be rare.

**A node that finds no bundle at its place is degraded, even if the storage answers.** A wrong folder in the config file and an expired storage key look alike from outside: the node goes on with its saved bundle, and removed access stays open. An earlier draft reported only a storage that does not answer.

**A node with a full disk keeps answering, and says that it is degraded.** The project owner chose to do what OPA does. Decisions come from memory and need no disk, and otherwise a full disk on every node would close every block at once. p2p-d says more than OPA, which only writes a warning to its log when an older bundle is already saved. The price is that a node which restarts while the storage cannot be reached goes on with the last bundle it saved. Access that was removed after that comes back until the node reaches the storage again.

**p2p-m keeps no earlier entries.** They may give access that was removed since. The cost is that wrong data cannot be undone, even with the master key. The right data has to be published again, and normally only its owner has it.

**p2p-m saves every change in the storage before it acknowledges it.** The storage therefore holds everything that p2p-m needs, and a new host can start from it. The price is that p2p-m answers nothing while the storage is down, not even requests that only read. It could be an old copy that does not know which apps are deleted and which access has ended. **Replaced on 2026-12-24:** p2p-m acknowledges a change as soon as its database has it. See [Postgres in place of the own part](#postgres-in-place-of-the-own-part) and [the bundle release](#the-bundle-release-at-intervals-and-with-a-request).

**If p2p-m and the storage differ, a person decides which side counts.** Neither side is always right. A p2p-m that was restored from a backup has forgotten the latest removals and deleted apps, and the storage still knows them. But a thief or a mistake can put an older state into the storage, and then only p2p-m and the nodes know better. Earlier drafts had five cases in which p2p-m decided alone, waited for a confirmation, or waited for a new series. One rule and two commands on the host are easier to get right in the middle of an outage. The price is that nobody can change anything until a person has acted. Decisions go on. A crash in the middle of a change needs no person, because p2p-m knows what it was about to save. If someone else has changed the storage since, a person decides here too. Otherwise an old host that comes back could undo what its replacement has done. **Replaced in part on 2026-12-24:** a person still decides about a bundle that p2p-m did not make. An older bundle of its own, or a missing one, needs no person any more, and the two commands are gone. See [p2p-m stops if the storage has another bundle](#p2p-m-stops-if-the-storage-has-another-bundle).

**After a loss, only p2p-m's own part of the storage counts.** It holds everything, and the bundle can be made from it again. So a bundle that is missing, old or half written never stops the team. The command shows the number of exactly this part, and a person compares it with the nodes. Each part has a valid signature of its own, so someone who can write to the storage could put back an older copy of one part only. If the command showed the number of the bundle, nobody would notice, and the secret of a deleted app would work again. **Replaced on 2026-12-24:** the storage has no own part of p2p-m any more. The database counts. See [Postgres in place of the own part](#postgres-in-place-of-the-own-part).

**After a restore from a backup, p2p-m skips version numbers.** p2p-m gives the numbers, so an older copy would give a number again that a node already has for another policy. An app that names this number would then get a policy that its team has never seen. The person who runs the command therefore says which bundle number the nodes show. If the nodes are ahead, p2p-m leaves out the next 100 numbers of every lock (FR-056). The price is that versions from after the backup are lost. Their teams publish them again, and their apps name the new numbers. **Replaced in part on 2026-12-24:** p2p-m still leaves out 100 numbers, but with every new series, and nobody has to say a number. See [p2p-m stops if the storage has another bundle](#p2p-m-stops-if-the-storage-has-another-bundle).

**The changes go into a log, and no call reads it.** Earlier drafts kept a change record in the storage and showed each team its part of it. The project owner wanted only the health check to remain of the operations about p2p-m itself. p2p-m therefore sends every accepted change to a place that the team that runs p2p chooses (FR-048). The storage then has nothing that grows for ever. The price is that an owner cannot look up who changed the lock. The owner has to ask the team that runs p2p. If that team loses the log, p2p has no second copy.

**Every installation has an ID, and a node stays with the installation it knows.** If p2p-m and the storage are both lost and someone sets up p2p-m before the backup is back, the new and empty state would otherwise reach every node within seconds and replace the last good copy.

**The storage must be able to refuse a write.** If two copies of p2p-m run by mistake, one could otherwise undo a removal that the other has acknowledged. S3 and R2 can do this, but not every service that speaks the S3 protocol can. **Replaced on 2026-12-24:** no write of p2p-m has a condition. See [No write with a condition](#no-write-with-a-condition).

**A node gets its bundle from the storage or from a person, never from both.** The project owner wants a node to pull from R2 or S3, and to update or dump its bundle when it sees the admin secret. On a node that pulls, the next pull would replace whatever a person had loaded, or that person could bypass p2p-m. So such a node can be dumped, but it refuses a load. A node without storage takes the bundle that someone loads. It checks no signature, because it has no p2p-m to sign for it. It trusts whoever holds its admin secret.

**The admin secret of a node is not the master key.** The project owner wrote "if sees admin secret", and also calls the master key the admin key. We read this as a secret of the node itself, which the team sets on its host. If nodes accepted the master key, one compromised node would see it, and whoever controls that node could then act on every app and every lock. With a secret for each node, they can only do what they can already do there.

**p2p-m and the nodes meet only in the storage.** The project owner chose storage such as R2 or S3, which OPA can use in the same way. A new node can then start while p2p-m is down, any number of nodes costs p2p-m nothing, and a node that was away simply takes the newest bundle. We dropped the direct connection from p2p-m to the nodes, because two ways for bundles to travel could disagree. The price is that p2p-m no longer knows which nodes are behind, so monitoring has to show that, and that a change arrives a few seconds later.

**Every node holds every lock.** Sending each node only what it needs would require knowing which apps use which node.

**Bundles are signed, not only hashed.** A SHA-256 shows that a file was damaged. But whoever can write to the storage can also write a new policy and its matching SHA-256. So p2p-m signs the list of hashes, and nodes hold only the key for checking. It signs its own part of the storage too, because otherwise someone could plant an app of their own there and make it the owner of a lock. A stolen key to the storage can then stop changes from arriving, but cannot change a lock. OPA offers the same, as an option ([signing](https://github.com/open-policy-agent/opa/blob/v1.23.3/docs/docs/management-bundles/index.md?plain=1#L536-L547)). One gap remains: someone who can write to the storage can put back an older bundle, and a brand-new node cannot know that it is old. **Since 2026-12-24** there is no own part in the storage, so p2p-m signs only the bundle. The tables in the database have no signature. See [No chain and no signed rows](#no-chain-and-no-signed-rows).

### No work in the background

**A program does something only because a request arrives, because it starts, or because it stops.** The project owner asked for this. Looking for a newer bundle, sending records, making a bundle release, and deleting old files are operations like any other. Each has one address, one answer with a state code, and one place in the code. A person can call it by hand and sees at once why it fails.

**A scheduler inside the container calls them every second, and the program decides what is due.** An ordinary cron has steps of one minute. That is too slow: a node looks every five seconds, and a change has to reach every node within the times in SC-005. So the image has a scheduler that knows seconds. If the scheduler set the time itself, then `poll_interval` would stand in two places, and the two could contradict each other. A call every five seconds would also miss every second look, because the last one always began a little later than its call.

**These operations have a port of their own that only the host or the container can reach.** On the public port, anybody could make a node work. A credential for the scheduler would be one more secret to look after, and would protect nothing: whoever is in the container already holds the secrets of the node. A stranger on this port could only ask for work that is not due, and gets the answer that nothing was due.

**A dead scheduler must not go unnoticed.** Without calls, a node keeps answering from the bundle that it has, and removed access stays. So a node that nobody called for sixty seconds says that it is degraded (FR-055). The program does not end when the scheduler ends, because answers matter more than fresh data (FR-053).

**A question never writes its own record.** It only puts the record into a buffer in memory. A slow or dead receiver then delays no answer (FR-013). If the node crashes, it loses the records of the last second.

**p2p-m saves within the request that asks for the change.** Requests that arrive while a save runs wait, and the next save takes all of them together. Nobody gets an answer before the storage has the change (FR-049). **Replaced on 2026-12-24:** the request saves the change in the database, and does not wait for the storage. See [the bundle release](#the-bundle-release-at-intervals-and-with-a-request).

### Two repositories

**p2p-d and p2p-m have one repository each, and the specification has its own.** The project owner left this to us. The code checker allows one project and one application code for each repository, and p2p has two codes, `p-p2pd` and `p-p2pm`. The two services also have their own releases and different people who run them.

**Shared code belongs to p2p-d.** Both must read a policy, a contract, and a bundle in exactly the same way, or p2p-m publishes something that a node refuses. A node decides what a valid bundle is, so the code is in its repository, and p2p-m holds a copy that a check compares byte for byte. The price is that a change in shared code needs two steps. The other way was a third repository only for shared code, which means three releases for one change.

**The Go package for apps is a module of its own inside the repository of p2p-d.** An app then gets no dependency of the node.

### The two APIs

The project owner asked to see both APIs before anyone builds them. The first version had 16 operations on p2p-d and 37 on p2p-m. The project owner found that far too many. Now there are 4 and 27, in [p2p-d.openapi.yml](contracts/p2p-d.openapi.yml) and [p2p-m.openapi.yml](contracts/p2p-m.openapi.yml). `contracts/serve_swagger.py` shows them in a browser. Its first lines say how to open the page from other devices in the same Tailscale network.

This is what went away, and what takes its place:

| Went away | Instead |
|---|---|
| Disabling and enabling apps, locks and versions | Delete the version, end the association, or delete the app. Nothing can be paused, except for the apps that ask for the current version. |
| Changing single items on a standalone node | Dump the bundle, change it, and load it again. |
| Separate operations to ask, approve, refuse and change access, and an ID for each association | One address for each pair of a lock and an app. The secret of the app asks there, and the secret of an owner gives. |
| Asking and approving in one request with two secrets | Two requests. |
| The first version inside the request that creates a lock, and the first entries inside the request that publishes a version | Three small steps: create the lock, publish the version, fill its data sets. |
| Replacing or removing all entries whose keys start with the same texts | Read these entries, and name their keys in one request. |
| A list of how each other version differs after a change | The answer names every other version of the lock that has data. |
| Changing names and descriptions | They are fixed. A new version has its own description. Metadata can change, one pair with each request. |
| Reading and changing limits | They are settings of p2p-m. |
| Confirming what the storage holds, and starting a new series | p2p-m stops if the storage has a bundle that it did not make. A person deletes the object `root` if the database must count. |
| Lists of changes | A log that p2p-m sends to a place that the team that runs p2p chooses. |
| Refused attempts in the record of changes | They are only counted. |
| Naming the reason for each confirmation | `confirm=true`, and only in one case. |
| Secrets of locks, second secrets, and the operations to make and end them | An app owns a lock. An app has one secret, and deleting the app ends it. |
| Numbers of versions that the owner picks | p2p-m counts. |
| A call for metrics | A few counts in the health check. |
| The bundle number in the answer to a change | The health check of p2p-m shows the newest number. A node with this number or a higher one has every change until then. |

The specification says what must be possible. It leaves most of these points open, so most of the choices are ours. Where the project owner decided, the text says so:

- **Each kind of error has one HTTP status, and only a node that is not ready answers with a status above 499.** Load balancers can remove a node after such errors. Otherwise one team's faulty policy could take a healthy node out of traffic for everyone.
- **All errors have the same form, and one table explains them.** Each operation lists its own state codes with their meaning.
- **A revision is a text without meaning, and only reading shows it.** A program has to read the revision before it reads its source. If the answer to a change handed over the next one, or if a program could calculate it, old data could get in with it. A text can also hold the series, so p2p-m recognises a revision from before a restore.
- **p2p-m asks for `confirm` only when everything else about a request is right.** A client that then repeats the request with `confirm=true` does not run into another refusal.
- **To refuse a request for more access, the owner gives the present access again.** To refuse an app that has none, the owner ends the association. Refusing then needs no operation of its own.
- **Loading a bundle may name the number of an earlier dump, but does not have to.** The header for this is `If-Match`, which is HTTP's own way to do it. A script that repairs a standalone node should use it. Someone who tries a policy on their own machine need not.
- **The list of apps shows only what the credential can see.** The project owner asked for this. The master key sees all apps, and the secret of an app sees only this app. A team that forgot its ID can therefore help itself. The two answers have different state codes, so a script notices when it runs with the wrong credential and its list is not complete. A wrong secret gets an error and never an empty list, because a typing mistake would otherwise look like "no apps". The price is that a team which lost its secret needs the team with the master key.
- **A credential goes only into the header.** The project owner asked for this. Logs can show addresses and bodies (FR-016).
- **Every answer has a message for people and a state code for programs.** A program can then tell two cases with the same HTTP status apart, and nobody has to read words from a message. A code never gets another meaning. The health check has none. A file has its code in a header, so that the file arrives unchanged (FR-059).
- **Metadata has one level, and every value is a text.** The project owner asked for pairs of a key and a value, and we made them strict. Nothing in p2p reads it, and data for decisions belongs in a data set with a contract. Every reader can rely on the simple form. It can be loosened later, but hardly tightened. Whoever needs nested JSON writes it as a text. An app can change its metadata after an approval, so it proves nothing.
- **One pair of the metadata changes with `PATCH`.** The project owner wanted one key in each request, and asked whether `PUT` or `PATCH` fits. The address names the whole app or the whole lock. `PUT` replaces what is at its address ([RFC 9110](https://www.rfc-editor.org/rfc/rfc9110.html#section-9.3.4)), and `PATCH` changes a part of it ([RFC 5789](https://www.rfc-editor.org/rfc/rfc5789.html)). An empty text removes the pair, as it does [at Stripe](https://docs.stripe.com/metadata). The price is that no pair can hold an empty text.
- **The status of a lock does not follow its newest version.** A lock is `ready` as soon as one version has all its data. Otherwise an unfilled version 2 would make a working lock look broken.
- **p2p-m takes a policy as a form with a real file, in one request.** The project owner wanted the policy as a file, and not as a text inside JSON. A policy of a lock and a shared policy use the same kind of form, so there is only one way. If the file came in a second request, a version could exist without code, and p2p-m could not check the code and the contract together. p2p-m keeps every byte. The bundle of a node stays one JSON document, because it must load again exactly as it was dumped.

## Who can do what

These are the operations of p2p-m. "Own app" means the app that the secret belongs to. An owner is an app with the access `owner`.

| Operation | What it does | App's secret | Data pass | Publish pass | Master key |
|---|---|---|---|---|---|
| `create_app` | Create an app, and receive its secret | anyone | anyone | anyone | anyone |
| `list_apps` | List apps | own app | no | no | every app |
| `show_app` | Show an app | own app | no | no | every app |
| `update_app` | Set or remove a pair of the metadata | own app | no | no | every app |
| `delete_app` | Delete an app and its shared policies | own app | no | no | every app |
| `create_lock` | Create a lock without a policy | yes, and the app owns it | no | no | yes, and nobody owns it at first |
| `list_locks` | List locks | the locks that it can use, or where its request waits | the same | no | every lock |
| `show_lock` | Show a lock with its status, and the facts that each version needs | the same locks, without versions while it has no access yet | the same | no | every lock |
| `update_lock` | Set or remove a pair of the metadata | an owner | no | no | every lock |
| `delete_lock` | Delete a lock with its policy and data | an owner | no | no | every lock |
| `list_associations` | List pending requests and associations | its own, and those of every lock that it owns | no | no | all |
| `set_access` | Ask for access to a lock, give it, or lower it | asks for its own app. An owner gives other apps what they asked for or less, and lowers it | no | no | gives and lowers any access |
| `end_access` | End or refuse the access of an app | own app, but not as an owner. An owner ends the access of other apps | no | no | yes |
| `show_policy` | Show the facts and the contract of a version | with read, read and write, or owner access | the same | no | yes |
| `read_policy_file` | Read the Starlark file of a version | with read, read and write, or owner access | the same | no | yes |
| `publish_policy` | Publish the policy, or its next version | an owner | no | for an owner | yes |
| `set_current_version` | Choose the version for apps that ask for `current` | an owner | no | no | yes |
| `delete_policy` | Delete a version with its data | an owner | no | no | yes |
| `read_data` | Read data | with read, read and write, or owner access | the same | no | yes |
| `change_data` | Change data | with read and write, or owner access | the same | no | yes |
| `share_policy` | Share a policy with other teams | for its own app | no | no | yes, and it then belongs to no app |
| `list_shared_policies` | List shared policies | every one | no | no | every one |
| `show_shared_policy` | Show the facts and the contract of a shared policy | every one | no | no | every one |
| `read_shared_policy_file` | Read the Starlark file of a shared policy | every one | no | no | every one |
| `delete_shared_policy` | Delete a shared policy. The copies in locks stay | the ones that it shares | no | no | every one |
| `release_bundle` | Bring all changes into the storage now | anyone | anyone | anyone | anyone |
| `check_health` | Check the health of p2p-m | anyone | anyone | anyone | anyone |

Creating and replacing the master key and changing limits are possible only on p2p-m's host. If the storage has a bundle that p2p-m did not make, only someone with the key of the storage can decide that the database counts. Someone with rights in the database can change the tables of apps, locks, access, versions, and data with SQL (see [No table for access rights of people](#no-table-for-access-rights-of-people)).

On a node, an app pass can only ask for decisions, and the admin secret can only dump or load the bundle. Neither works in p2p-m, and a node accepts no other credential. The keys to the storage and the signing key belong to machines, and give nobody authority in p2p-m.

### Map of the surfaces

The project owner asked for this map, and decided that two kinds of apps get no level and that pipelines get a pass. It shows what each app and each credential reveals. "Who" is the data, and "how" is the policy.

| Surface of an app, for each lock | Level | Knows who | Knows how | Can change |
|---|---|---|---|---|
| Waits for approval | none yet | no | no | nothing. It sees the name, the description and the metadata of the lock |
| Protects a code path, and knows neither | `use` | only by trying IDs, or if the policy returns its data | no | nothing |
| Also knows who, but not how | no level | yes | no | nothing |
| Knows how, but not who, such as a reviewer | no level | no | yes | nothing |
| Knows both | `read` | yes | yes | nothing |
| Program that fills the data, with a data pass | `read_write` | yes | yes | who gets in, at every app that uses the lock |
| Pipeline that publishes policies, with a publish pass | no level, the pass comes from the secret of an owner | no | only what it publishes itself | it adds versions. It cannot change, delete or switch one |
| Owner | `owner` | yes | yes | everything on the lock, except that it cannot end or lower its own access. It does not see which app asked a node about which caller, or who changed the lock |

| Surface of the team that runs p2p, for all locks | Sees | Can change |
|---|---|---|
| Master key | every app, lock, policy, shared policy and all data in p2p-m. Nodes refuse it | everything in p2p-m |
| Admin secret of a node | every policy and all data | the bundle of a node that does not pull |
| The machine of a node | the same | what this node answers |
| Read access to the storage | the same | nothing |
| A user of the database with rights on the tables | every app, lock, policy, shared policy and all data in p2p-m | the same tables. The log of changes names the user |
| Decision records | which app asked about which caller, and the result | nothing |
| Log of p2p-m | who changed what, but never a value | nothing |

Without any credential, someone who reaches the services can create an app and see both health checks, which show counts and no names. With the secret of any app, they can also read every shared policy, and see the ID and the name of the app that shares it (FR-060). The person behind a request never touches p2p.

**`use` hides the data only as long as the nodes stay with the team that runs p2p.** Every node holds everything. A team that runs its own node, has its admin secret, or can read the storage can therefore read every lock. Even without that, trying IDs is fast. At the speed of our [test server](#what-we-measured), a million questions take about six seconds. The project owner accepted this risk (FR-033).

**There is no level for an app that knows who, but not how.** With the data and the answers, such an app could work out most of the policy, so the level would promise a secrecy that does not hold. The price is that an app which only needs the data also sees the policy.

**There is no level for an app that knows how, but not who.** The owner can send the policy file to a reviewer. The price is that p2p does not help with this, and the reviewer depends on the owner.

**A pipeline gets a pass that can only publish, and not a level (FR-062).** A stolen secret of an owner lets anyone in and can delete the lock. A stolen publish pass can add versions, but it cannot change one that is in use. The price is one more credential to protect. Together with an app that has `use`, it can also read the data of the newest version, by publishing a policy that returns it.

**The levels are a ladder, and not a free mix of rights.** We considered mixes and dropped them, because some of them promise a secrecy that does not hold. For example, an app that can publish and also gets answers can read all data. The price is that an app sometimes gets more than it needs.

## Where each kind of data comes from

| Data | Who supplies it | How often it changes | Where it travels |
|---|---|---|---|
| The caller's ID | The app, after checking the login | Every question | Question |
| The thing being opened, such as its organization, project and state | The app, from its own database | Every question | Question |
| The current time, if a policy needs it | The app | Every question | Question |
| What is known about callers or things, such as memberships, plans or allowed services | Whoever keeps that knowledge, as the lock's owner or as an app with write access | Minutes to days | Bundle, once for each version |
| Settings that change on their own, such as a limit | The lock's owner, or an app with write access | Days | Bundle, in the version's data |
| Fixed settings of a rule, such as which roles may enter | The lock's owner, in the policy file. In a shared or built-in policy, whoever wrote it | Rarely, always with a new version | Bundle, with the policy. The storage holds equal files only once (FR-063) |
| Which version is current, if any (FR-064) | The lock's owner, or the master key | When one of them switches it | Bundle, hidden from policies |
| Apps, associations, and what checks an app pass | p2p-m | Rarely | Bundle, hidden from policies |

Facts about single things, such as which organization an event belongs to, do not belong in the bundle. Ten million of them would take about 780 MB as JSON, and the app already knows the one it needs.

## What OPA does today

These points shape the reliability goal, because they are places where OPA can be improved on. OPA already does much of the rest well. It keeps answering from its last good bundle without a time limit, refuses a damaged bundle, and can save bundles to disk so that it can restart without its bundle server. "Read from code" means that nobody has reproduced it.

- **It can answer before it has a policy** when it gets its policies as bundles. A question about something undefined returns status 200 without a result ([REST API](https://github.com/open-policy-agent/opa/blob/v1.23.3/docs/docs/rest-api.md?plain=1#L809-L816)). In our test it did so with no policy loaded, and also when the path was misspelled. OPA's documentation advises checking its health address before sending questions ([operations](https://github.com/open-policy-agent/opa/blob/v1.23.3/docs/docs/operations.md?plain=1#L56-L58)).
- **Its health check covers only the first activation of each bundle.** After that it stays healthy however old a bundle gets. The age appears in its status reports instead ([REST API](https://github.com/open-policy-agent/opa/blob/v1.23.3/docs/docs/rest-api.md?plain=1#L1874-L1878)).
- **It can go back to an older bundle** if a lagging server offers one. A setting that is off by default prevents this when the server supports it ([bundles](https://github.com/open-policy-agent/opa/blob/v1.23.3/docs/docs/management-bundles/index.md?plain=1#L172-L179)).
- **It says little when it cannot save a bundle.** It uses the bundle all the same. If an older one is already saved, it only writes a warning to its log ([plugin.go](https://github.com/open-policy-agent/opa/blob/v1.23.3/v1/plugins/bundle/plugin.go#L758-L780)). Read from code.
- **Its server sets no time limit on a decision.** A decision does stop when the caller disconnects ([rego.go](https://github.com/open-policy-agent/opa/blob/v1.23.3/v1/rego/rego.go#L2411-L2421)). Read from code.
- **One slow decision plus one update can hold up every other decision** until the slow one ends or its caller gives up. A decision keeps a read lock until it has answered ([server.go](https://github.com/open-policy-agent/opa/blob/v1.23.3/v1/server/server.go#L1756-L1762)), and an update waits for the exclusive lock ([inmem.go](https://github.com/open-policy-agent/opa/blob/v1.23.3/v1/storage/inmem/inmem.go#L236-L242)). We reproduced it: while one policy ran for 4.2 seconds, a single update made other decisions and the health check wait for 2.3 to 3.3 seconds.
- **Its decision log buffer has no size limit by default.** A limit can be set ([configuration](https://github.com/open-policy-agent/opa/blob/v1.23.3/docs/docs/configuration.md?plain=1#L850-L852)).
- **Partial bundle updates can give wrong answers while they are applied** ([issue 9761](https://github.com/open-policy-agent/opa/issues/9761)). The report shows none with full bundles. The fix is merged but not in 1.23.3.
- **It uses about 20 times the size of the raw JSON in memory** ([policy performance](https://github.com/open-policy-agent/opa/blob/v1.23.3/docs/docs/policy-performance.md?plain=1#L1094-L1112)). In our test it was about 12 times for one million entries.

OPA is strong where many rules differ only by a constant, because it indexes them. p2p avoids that contest between locks, since the question names the lock. It does not avoid it inside one policy.

## What we measured

A throwaway Starlark server was compared with OPA over HTTP on 2026-12-22. It checked who was asking, ran policies under limits, and refused some risky uses of Starlark. It had no encryption, no decision records and no p2p-m behind it. Decision records were switched off in OPA too. OPA ran with the fastest of the setups that we tried. Each system had 4 of the 20 processors of a shared machine. The numbers show what is possible. They do not show that the goal is met.

The ratio is the Starlark server's result divided by OPA's, from five pairs of runs, with the 95% confidence range.

| Policy | OPA, questions per second | Starlark, questions per second | Ratio |
|---|---|---|---|
| Looks up a role among 100,000 entries | 62,567 | 174,215 | 2.79 (2.75 to 2.83) |
| One of 10,000 small locks | 75,383 | 178,837 | 2.39 (2.35 to 2.43) |
| 1,000 rules, written as a table | 78,086 | 162,446 | 2.07 (1.94 to 2.21) |
| **The same 1,000 rules, tried one by one** | 78,086 | 15,085 | **0.19 (0.18 to 0.21)** |
| OPA compared with itself | 62,412 | 62,518 | 1.00 (0.99 to 1.01) |

What we take from it:

- **Lookups leave room.** In the first three rows, a typical answer also took only a little more than half of OPA's time. The project owner asked to match or beat OPA, so SC-001 allows no margin for questions per second, and the test suggests that lookups can reach that. Much of the lead probably comes from the small server and not from Starlark, because reading the question and running the policy took only about 3.4 of its 22 microseconds of processor time per question. Encryption and decision records, which SC-001 requires of both systems, will make the lead smaller.
- **Long lists of rules lose clearly.** We estimate that Starlark falls behind at about 100 rules. The limit of 100,000 steps stops long lists too. With the present version of starlark-go and our guards, we calculate about 3,000 turns of a loop with two guarded operations, and this must be measured again.
- **The slowest answers need a quieter machine.** The time within which 99% of the answers arrive differed by up to 1.5 times between OPA and itself. SC-001 therefore has a margin there, and requires a comparison of OPA with itself.
- **The limits worked.** A text of 1 GB, a list of 4.8 GB and repeated doubling were each refused within 2 ms. Without the limits, doubling ended the process. These are single runs.
- **Memory is about the same, if Starlark dictionaries hold the data.** With one million entries, the Starlark server used 225 MB and OPA 243 MB, or 524 MB with the setting that makes it read faster. These are single runs too. The numbers under [The form in memory](#the-form-in-memory) are higher, because the data there has longer keys, and the servers had answered far more questions.
- **The limits and the checks on policies together cost 4 to 6% for lookups and 39% in the list of rules.** Some of these checks have been dropped since.
- **Not measured:** speed while data changes, which is check 4 of SC-001. Speed with 1,000,000 entries came later, and is under [The form in memory](#the-form-in-memory). For the 10,000 locks, two more ways to set up OPA could not be tried, because preparing them took more than five minutes.

## What others call this, and who did it before

The project owner asked for this, and the answer is yes: almost every part has been done before. No single name covers the whole. The closest one is **externalized authorization**. The OpenID Foundation's working group on the subject [uses it too](https://openid.net/wg/authzen/charter/), and says that such designs are commonly called "P*P" architectures, after the names of their parts. Policies written as code are called *policy as code*. That an owner decides who gets access is called [*discretionary access control*](https://csrc.nist.gov/glossary/term/discretionary_access_control).

| In p2p | What others call it |
|---|---|
| p2p-m | Policy administration point (PAP) |
| p2p-d | Policy decision point (PDP) |
| The guard | Policy enforcement point (PEP) |
| The master key | Super admin |
| An app asks, and the lock's owner approves | Access request and contract, in MuleSoft. A contract there is the approved access, and not the shape of the data |
| The app names a version that never changes | Pinning a model, in OpenFGA |

The first three names come from [NIST SP 800-162](https://nvlpubs.nist.gov/nistpubs/specialpublications/nist.sp.800-162.pdf), which also says that decision and enforcement can be central or distributed. One word can mislead. In [textbooks](https://huichen-cs.github.io/course/CSCI451/2015Fall/notes/lecture16_ring_based_access_control.pdf), "locks and keys" means that the caller holds a key which fits the lock. In p2p the caller holds nothing.

These come closest:

- **[Athenz](https://github.com/AthenZ/athenz/blob/master/docs/data_model.md), from Yahoo.** Teams own their domains and a super admin stands above them. Services fetch signed policy files and [decide locally](https://github.com/AthenZ/athenz/blob/master/docs/system_view.md). Its policies are lists of roles and not programs, and [they expire](https://github.com/AthenZ/athenz/blob/master/docs/zpu_policy_file.md).
- **[MuleSoft](https://docs.mulesoft.com/exchange/to-request-access).** An app asks for access to an API, the API's owner approves, and gateways [keep a copy of what was approved](https://docs.mulesoft.com/mule-gateway/mule-gateway-gatekeeper). It guards whole APIs, not a block of code.
- **Netflix with OPA, in 2017.** A portal, distributors, and an agent next to each app that holds [policies and their data](https://raw.githack.com/mm-k8s-ug/kubecon-slides/master/slides/2017-kubecon-na/How%20Netflix%20Is%20Solving%20Authorization%20Across%20Their%20Cloud%20%5BI%5D%20-%20Manish%20Mehta%20&%20Torin%20Sandall,%20Netflix%20-%20Manish%20Mehta%20Netflix%20AuthZ%20V4.pdf). We found no approval by an owner and no version named by the app.
- **[OpenFGA](https://openfga.dev/docs/getting-started/immutable-models) and [Cerbos](https://docs.cerbos.dev/cerbos/latest/api/).** Both let the caller name a version. If it names none, OpenFGA takes the newest one and Cerbos a default. p2p refuses. An app that wants to follow the lock's owner has to ask for `current` (FR-064).

We found no system that combines all of these: a check with a name and an owner whose policy is a real program, an owner's approval of each app that local nodes enforce, and a version that the app has to name, by its number or as `current`. That does not prove that there is none. We did not search patents, and private systems are not visible.

## Attacks on the text

The project owner suggested letting agents attack the specification. Four did, on paper, because nothing has been built. Each started with something different: an app of its own, stolen credentials of a lock, copies of stored data and a place on the network, or nothing but honest mistakes. They listed 48 attempts that the text already stopped, some of them alike, and found 15 ways around it. The table shows where each one stands after the project owner's answers of 2026-12-22. Each should become a test.

**The left columns keep the attacks as they were made, and the right columns say what holds now.** When most of these attacks were made, a lock had a secret of its own. Now an app owns the lock (FR-031). Where a left column speaks of a lock's secret, read it as the secret of an app that owns the lock. Some repairs went away together with the rules they belonged to. Those rows say so, also where the attack works again.

| # | What went wrong | Where it stands |
|---|---|---|
| 1 | Someone says they lost a lock's secret, and the team that runs p2p gives them a new one. | A lock has no secret any more, and nobody gets a new secret for an app that exists (FR-046). The attack has moved. Someone can ask the team with the master key to delete an app, or to make another app an owner. That team has to check this over a contact that does not come from p2p-m (FR-044). Nothing in p2p forces it to. |
| 2 | An imitator is asked to confirm their own ID, through the contact that they entered themselves. | The documentation warns about it (FR-032). The contact has become metadata, which can imitate a team just as well, and so can a name. Only the ID counts. An app can no longer browse the locks of others, so it needs the ID from the other team anyway. p2p cannot check who is asking. |
| 3 | An entry is removed before it exists. An older upload then adds it. | The older upload is refused (FR-040). |
| 4 | After a restore, revision numbers repeat, and an upload from before it brings back a removed entry. | After a restore, p2p-m begins a new series, and refuses every earlier revision (FR-056). |
| 5 | After a restore, a secret that had been replaced can read again. | p2p-m stops and refuses every request as long as the storage has a newer bundle than its database (FR-056). If a person then decides for the database, the secret works again. Secrets are no longer replaced, so today this is the secret of an app that someone deleted. |
| 6 | p2p-m is lost before anything else has a record of the latest removal. | Every change is in the database before p2p-m acknowledges it (FR-049). If the database is lost, only its backup helps. |
| 7 | Entries added with a stolen data pass stay after the secret was replaced, and nobody is told. | Accepted. The entries stay, and p2p-m tells nobody. The log of changes names the app and the keys (FR-048), but only the team that runs p2p can read it. It does not separate the thief from the team, because both use the same pass. An owner can compare the data with its source. A stolen secret or pass is the problem of its team, as the project owner decided (FR-044). |
| 8 | A connection that was opened with an ended secret stays open. | It ends with the app, because only the deletion of the app ends its secret (FR-044). |
| 9 | A stolen data pass fills up the app's space, so the app's other locks cannot block anyone. | An owner removes what the thief added, which no limit stops. Until then, the master key can add the entries (FR-030). A lock now counts for every app that owns it, so the thief fills the space of all of them. Any other owner or the master key can lower the access of the app. The pass itself ends only with the app (FR-041). |
| 10 | A node runs standalone for a while, goes back to the storage, and misses a removal. | A node always ends up with exactly what the storage holds (FR-050), and never uses a bundle it saved in the other way (FR-015). |
| 11 | An empty export leaves nobody on a list of blocked callers. | Refused unless it is intended (FR-043). Smaller losses and entries removed one by one still get through. A SHA-256 does not help, because an empty export has a correct one. |
| 12 | An app misspells the name of a fact that is not required, and the policy uses its fallback value. | The question is refused (FR-007). |
| 13 | A policy uses the text "false" as a condition, and it counts as true. | Refused where the policy or the contract declares true or false (FR-007, FR-036). Otherwise left to the policy's author, as the project owner decided. |
| 14 | A blocked pair holds a number and the question holds a text, so they never match. | Refused where the contract declares texts (FR-036). Otherwise left to the policy's author. |
| 15 | A script loads an old bundle file on a standalone node and undoes a removal. | Refused if the script names the number that its file was made from (FR-014). A load replaces everything, so whoever loads a file answers for it. |

One more reviewer then attacked the delivery through storage, again on paper. It listed ten attempts that the text stopped and found eight ways around it:

| What went wrong | Repaired by |
|---|---|
| Someone who can write to the storage plants a secret of their own in p2p-m's part. p2p-m takes it over, and the lock is theirs. | This cannot happen any more. p2p-m takes over nothing from the storage. |
| The storage goes back to an older state. p2p-m restarts and takes that over, and removed access returns. | p2p-m sends its newest bundle again (FR-056). It takes over nothing from the storage. |
| Two copies of p2p-m run by mistake, and one undoes a removal that the other has acknowledged. | Several p2p-m can run now. All of them use one database, and one row there puts all changes into one order (FR-066). |
| The storage is damaged, and p2p-m refuses every request, even with the master key. | A bundle with a wrong signature stops p2p-m. A person deletes the object `root`, and p2p-m sends everything again (FR-056). |
| After a change of the signing key, nodes that restart refuse every bundle. | p2p-m puts out a new bundle with the new key (FR-057). |
| The master key ends a thief's secret, and nobody is told what the thief has changed. | The log of changes shows it (FR-048), also after the deletion of the app. Only the team that runs p2p can read it, so this team has to look there and tell the owners of the locks. No rule makes it do so. |
| Someone raises the limit on the whole bundle, and every node with too little disk space stops. | Such a node keeps answering (FR-051). |
| p2p-m crashes in the middle of a change, and nodes never receive it. | A change is one transaction in the database, so it is there completely or not at all. The next bundle release brings it to the nodes (FR-056). |

It also found eleven places where the text contradicted itself or left something out. Those are repaired as well.

A reviewer with another model, Fable 5.2, then challenged the contract, attacked these repairs and checked the split into packages. It found eight ways around the text. Three of them needed a contract that changes, which no longer happens now that locks have versions. These are the other five:

| What went wrong | Repaired by |
|---|---|
| Someone who can write to the storage puts back an old signed state before a new p2p-m starts, and p2p-m takes it over. | This cannot happen any more. p2p-m takes over nothing from the storage. |
| p2p-m and the storage are both restored from a backup, and every node refuses their bundles, because the number is too low. | A person deletes the object `root`, and p2p-m begins a new series (FR-056). |
| A signing key that leaked and was replaced keeps working everywhere, because one node is cut off and the team has to wait for it. | Each node loses the old key for checking as soon as it has the new number (FR-057). |
| Two copies of p2p-m run by mistake, and a secret that was ended at one can still read at the other. | Every p2p-m asks the same database at each request. A p2p-m with another database stops as soon as it sees a bundle that it did not make (FR-056). |
| Locks that were made with the master key share one limit, and one team's data stops another team. | A lock without an owner has limits of its own. As soon as an app owns it, it counts for this app (FR-030). |

It also named sixteen contradictions and gaps between the packages. They are repaired too, unless versions made them disappear.

Then the project owner asked for versions of policies, and for a group of agents to look for holes in that idea. Eight did, each from another side, before anything about it was written into the specification. They reported 37 findings, many of them alike. Three others tried to refute every one, and 34 were still standing after a majority vote. This is what is behind them. The last two rows come from the three, and nobody has tried to refute those.

| What can go wrong | Where it stands |
|---|---|
| A version lets the wrong people in, and nobody can repair it for the apps that name it. | Accepted by the project owner. It can be deleted at once, and its entries can be changed (FR-037, FR-039). If it is the current version, a switch has to come first. The switch already repairs it for the apps that ask for the current version (FR-064). |
| Someone is removed from one version, and another version still lets them in. | The project owner leaves this to whoever looks after the data. One request can change all versions with the same contract, and p2p-m names every other version of the lock that has data (FR-039). |
| A version is deleted by mistake or by a thief, and every app that names it stays closed. | The number never comes back (FR-037). The owner publishes the policy again under a new number and fills its data again, and every app that named the old number needs a change in its code. This is worse than before. It is the price of a rule that never lets old code meet another policy. The deletion of the current version is refused (FR-064), but a thief with the secret of an owner can switch to none first. |
| Nobody knows who still uses a version, so it is deleted too early or never. | An owner can list every app with access (FR-033), but p2p-m no longer names them before a deletion, and no deletion asks for a confirmation. A deletion that comes too early has therefore become easier. Only the decision records show who really asks for the version (FR-013). |
| Version 5 in staging is not the same policy as version 5 in production. | This is normal now, because p2p-m counts in each installation on its own (FR-035). The number belongs in the settings of the app, next to the ID of the lock, which also differs. Nothing notices a number that someone took from the wrong installation. An app that asks for the current version needs no number (FR-064). |
| The storage is lost, a new series begins, and every version gets another name. | Versions keep their numbers. With each new series, p2p-m skips one hundred numbers for every lock, so that a number never means two policies (FR-056). |
| A node was cut off before a version was published, and closes the blocks of every app that has moved to it. | The node says that it does not know the version, and the guard tries another connection (FR-002, FR-026). |
| An app takes the version from a request, and a stranger chooses the rule that judges them. | The guard fixes the version together with the lock (FR-021). |
| An app combines a version with data that was not made for it. | An app names no data (FR-001, FR-003). |
| An app that was approved with version 5 in mind asks version 1, which says more. | The page of the API says that the access covers every version (FR-033). |
| An owner deletes a version whose data 50 other locks read. | This cannot happen any more, because a lock reads only its own data (FR-003). |
| Someone copies the old entries, one of them is then removed, and the copy brings it into the new version. | p2p-m can copy them itself (FR-035). For another shape, the documentation gives a safe order (FR-040). |
| A version is enabled again after months, with entries that nobody has updated. | This cannot happen any more. A deleted version never comes back (FR-037). |
| A new release of p2p-d cannot load one old version, and the whole lock closes. | Only that version gives no decision (FR-052). |
| A new app picks a version that is known to be faulty. | The owner deletes the version, or tells the team when it asks for access. The description of a version cannot be changed, but the metadata of the lock can (FR-032). An app that asks for the current version leaves the choice to the owner (FR-064). |
| A slow old version uses up what its lock may run at once. | There is a limit for each version too (FR-012). |

At the end, three fresh reviewers read the finished text. One looked for leftovers from before versions and for contradictions, one for holes in the new rules, and one at the split into packages. They reported 30 findings, three of them twice. These are the ways around the text that they found:

| What went wrong | Repaired by |
|---|---|
| The master key stops a version. Whoever holds the lock's secret publishes it again, and it is open. | Nothing stops the publication any more. An owner, or a pipeline that still sends the policy, can publish it again. It then gets a new number, which no code names, and it is not the current version (FR-037, FR-064). So it opens nothing until a team names it or an owner switches to it. If an owner does that on purpose, the master key can take the lock away from this app (FR-046). |
| A list of blocked callers is still empty in a new version. A program adds one caller, and all the others get in. | A policy fails until the data set was filled as a whole (FR-034). |
| Someone exports entries, one of them is then removed, and the export becomes the first data of a new version. | The first complete data of a version is refused if any version has changed since (FR-040). |
| Access is taken away by changing a value or by adding an entry, and nobody hears that another version differs. | p2p-m names every other version of the lock that has data (FR-039). |
| A whole lock is enabled again after months, or old entries are copied, and nobody hears how old they are. | Nothing can be enabled any more. p2p-m copies only from the newest version, and never looks further back (FR-035). If nobody kept that version up to date, the new one starts with its old entries, and p2p-m does not say so. |
| A script publishes a version under the largest possible number, and no version can follow it. | This cannot happen any more, because p2p-m gives the numbers (FR-035). |
| A test script creates an app in every run until the bundle is full, and nobody can add a blocked caller. | The number of apps is limited, and the team that runs p2p can raise the limit on the bundle (FR-030). Apps can also be deleted now (FR-044). |
| p2p-m is restored from a backup, and a thief puts an old signed state into the storage. Both agree, and nobody is asked. | After a restore, a person compares the number of p2p-m with the number of a node. If the node has a higher one, the person deletes the object `root` (FR-056). |

The other findings were leftovers, unclear sentences, and gaps between the packages. They are repaired too.

One more reviewer then looked for errors in these repairs and found three. A copy of a data set that was never filled counted as filled. An old export could fill a version just after that version was published. And p2p-m had no clear way to start when it and the storage were both restored from a backup. The rules now cover all three (FR-034, FR-040, FR-056).

When the two APIs were written, two fresh readers compared one file each with the specification, and acted out the user stories with nothing but the described requests. Every story works. Most of their 46 findings were places where two programmers could have built things that do not fit together. The same readers then checked the repairs and found 12 smaller gaps, most of them made by the repairs. All of these are repaired in the API files as well, but nobody has read the last corrections again. Three of the first findings were gaps in the specification too:

| What went wrong | Repaired by |
|---|---|
| A standalone node cannot save a change and loses it in a restart. Later it gives the same number to another change. An update that was prepared from the lost state then brings back removed access. | A number never comes back with other content (FR-050). |
| An upload names the same person among the new and among the removed entries. One server would let that person in, another would not. | p2p-m refuses such an upload (FR-036). |
| A thief uses a lock's stolen secret to approve an app of their own in one step. The record names only the app's secret, so the list for the stolen one does not show the approval. | Every request has one credential now, so the log cannot name the wrong one (FR-048). It cannot tell the thief from the team, because an app has only one secret. |

Then the project owner decided that a lock reads only its own data and that nothing limits publishing, and proposed classes of access for approved apps. Three agents attacked this change on paper. One was an app with such access, one a thief with each kind of stolen secret or pass, and one made nothing but honest mistakes. They reported 31 findings, several of them twice. None found a way for an app to raise its own access or to act as a lock's owner. This is what they found instead:

| What went wrong | Repaired by |
|---|---|
| An upload that began before the owner took an app's access away arrives after the clean-up, and a caller gets in. | p2p-m checks the rights again when it saves (FR-045). |
| A thief with a lock's stolen secret gives write access to an app of their own. The secret ends, and that app goes on. | That app still goes on, and the long order against it is gone. Access stays when the app that gave it is deleted, also `owner`. Any other owner finds the app in the list of associations and ends its access (FR-033). If the thief removed all other owners, only the master key can do this (FR-046). The log of changes shows who gave the access (FR-048). |
| The owner gives an app its access back, and an old stolen data pass works again. | This still works as long as the app exists, because a pass ends only with its app (FR-041). After a theft, an owner should give the access to a new app, and not back to the old one. |
| A thief asks for write access with the stolen secret of a real app. The owner asks that team whether the ID is theirs, and it is. Or an approved app takes the name of another one and gets its access. | The owner confirms the request and the access with the other team, and not only the ID (FR-032). |
| An app replaces 100,000 entries and plants one. The record shows 100,000 keys. | The log names only keys that were added, changed or removed (FR-048). |
| An owner does not expect that an app with write access can undo the owner's own removals or erase everything, or that one with read access also sees data sets that come later. | The documentation says what each kind of access means (FR-033). |
| An app has two associations with a lock. The owner ends one of them, and the other goes on. | There can be only one, because a lock and an app have one address (FR-033). |
| An app asks a lock and forgets the other lock that holds the shared data. Someone who left still gets in. | The answer of the other lock is a required fact, so without it there is no decision (edge cases). |
| The first update by a small team's own program is refused, so the team puts the lock's secret into that program. | This first refusal is gone. The app owns the lock that it creates, so its data pass can change the data there at once (FR-031, FR-041). |
| One program needs 50 data passes, or has one that p2p-m does not know yet. | An app has one data pass for all its locks (FR-041). |
| A removal waits behind large uploads, and SC-005 is still met. | For a removal, the time starts when p2p-m receives the request (SC-005). |
| Other apps change entries so often that the first data of a new version is refused again and again. | A documented order says how to pause them without losing a removal (FR-040). |

We did not follow four of their proposals:

- **A confirmation before someone ends the association of an app that writes.** Taking access away should take one request.
- **Not counting the locks that a thief created.** A thief can use up the 100 locks of an app. Its team can delete these locks or create another app, and the limit can be raised.
- **The old access next to the new one in the log of changes.** The record before it already shows the old one.
- **A record of who reads.** That would be a new mechanism. The documentation tells owners that reads are not recorded.

Two fresh readers then read everything once more, one the specification and one both API files. They reported 34 findings. The two most serious ones were in orders that the documentation has to give. A program could carry someone who had left into a new version, because nobody told it to compare its entries with their source. And the steps after a theft missed a secret that the thief had made and ended again. All 34 were repaired. One of the readers then checked the repairs and found six smaller gaps.

Then the project owner asked for far fewer operations. Some of the repairs above disappeared together with what they had repaired, and the tables show the present state.

Two fresh agents then looked at the smaller version, again on paper. One acted out every story with nothing but the described requests, and reported 16 findings. The other attacked the simpler rules, partly with small models of them, and reported 19. Some of them were the same. These were the ways around the text:

| What went wrong | Repaired by |
|---|---|
| One owner lowers an app's access. A second owner approves the app's earlier request a moment later, and the access is back. | The first answer ends the request, so the second owner can only give the same or less (FR-033). The app can ask again. The second owner then sees a new request, but not that a colleague has just lowered the access. |
| A data set gets a new name in the new version. A removal in the old version is not carried over, and the answer says that no other version is left. | The answer names every other version that has data, and the documented order covers new names (FR-039, FR-040). |
| A thief lets an app of their own in, or creates a lock with an app's stolen secret. The team ends the stolen secret, and both go on. | Both still go on, and no documented order covers them any more. The team can look through the locks and associations of its app before it deletes the app. An app of the thief at a lock of the team loses its access through another owner or the master key. A lock of the deleted app stays with its data, and only the master key can delete it if no other app owns it (FR-044, FR-046). |
| A thief puts back an older copy of p2p-m's own part of the storage. The bundle still shows the newest number, so a person takes both over, and an ended secret works again. | This cannot happen any more. The storage has no own part of p2p-m. |
| An old host of p2p-m comes back and completes a change that it began before its replacement took over. | A change exists only in the database, so the old host has nothing to complete. |
| Someone puts the empty state of a new p2p-m into the storage. Every node takes it over and loses the last good copy. | p2p-m stops if the storage has the bundle of another installation, and a node refuses such a bundle (FR-050, FR-056). |
| A program sends a revision that p2p-m never gave, or one from before a restore, and an old upload gets in. | A revision is a text without meaning, and p2p-m recognises both (FR-040, FR-056). |
| The team replaces a leaked signing key, and p2p-m itself still accepts the old one. | The documented order covers p2p-m too (FR-057). |
| Someone puts a signed bundle from staging into the storage of production. | Each installation has its own ID and its own signing key (FR-047, FR-057). |
| Someone dumps or loads a node with its stolen admin secret, and nobody can see it. | The node records both (FR-014). |

The other findings were unclear words, and places where two programmers could have built things that do not fit together.

The same two agents then checked the repairs. They found 14 smaller gaps, some of them in repairs that they had proposed themselves, and the rules became simpler again. One of the two then looked at these last changes, partly with a model. The holes stay closed, and three small points in the wording are corrected. One more reviewer found that every short outage of the storage would have needed a person, which is corrected too. One rare case was accepted then. If one owner gave access and another ended it while a third still looked at the state before both, the third could give it again without noticing. This case is gone. The first answer ends the request, so the third owner has nothing left to approve (FR-033).

### Attacks since an app owns its locks

Then the project owner went through the management interface point by point. Locks lost their secret, p2p-m began to number the versions, and the publish pass and shared policies were added. Two independent readers checked the page with the publish pass and reported 16 findings. Three reviewers then attacked shared policies on paper, one looking for abuse and leaks, one at the life of a policy and its data, and one as a newcomer. They reported 19. One more reviewer read the result and found six. Three others read the smaller page of p2p-d and reported 22. All of these were worked in. The tables also name risks that come from the decisions themselves.

**An app has one secret, and whoever holds it can do everything that the app can do.** The project owner decided that a lost or leaked secret is the problem of its team. That keeps the rules short. It costs the spare secret, the replacement without downtime, and the call that listed what a thief did.

| What can go wrong | Where it stands |
|---|---|
| A thief with the secret of an app deletes the app, or the locks that it owns. | Accepted. Nobody can undo it (FR-028). A confirmation would not help, because the thief confirms too. A second app that only owns the locks keeps the secret of the running app harmless for them (FR-044). |
| Someone deletes the wrong app, lock or version by mistake. | Accepted. The project owner did not want a confirmation. p2p-m refuses a deletion with a query or a body, so a try to remove one pair of the metadata cannot delete the whole app (FR-028). |
| A secret leaks, and the team deletes its app at once. The app was the only owner of its locks. | The locks go on deciding, but only the master key can manage them. The team makes another app an owner first (FR-044). |
| A script asks again for less access than its app has, and lowers it without a word. | A request never lowers the access of its own app (FR-033). |
| A clean-up script ends the access of the only owner, and the lock belongs to nobody. | An owner cannot end or lower its own access (FR-031). |
| A script refuses everything that waits, and also ends the access of its own app at other locks. | The filter for pending requests shows only those that the caller can answer (FR-033). |
| An owner makes another app an owner, and this app goes over its limits. | p2p-m refuses it (FR-030). |
| Someone tries IDs to find out which locks exist or what an app is called. | An app gets the same answer for every lock that it cannot see, and the same is true for the ID of every other app (FR-028, FR-032). An owner gets the same answer for an app that did not ask and for one that does not exist. So far, only the API page of p2p-m says this, at `set_access` and `end_access`. |
| An app with `use` asks about every caller it can think of, and learns who gets in. | Accepted by the project owner (FR-033). It does not take long. At the speed that we measured, a million questions take about six seconds. A policy can even return its data directly. An owner should give `use` only to an app that may know every answer of the lock. The decision records show such a scan (FR-013). |

**A shared policy never changes, so nobody can attack a lock through it later.** The first idea was a live link, where the team that shares a policy can change it at any time. A mistake or a stolen secret of that team would then have reached every lock at once. What remains is the moment in which an owner chooses a policy.

| What can go wrong | Where it stands |
|---|---|
| Someone shares a policy with a back door, under a name that looks like another team. | p2p does not prevent it, because every app can share. The owner can read the file first, it cannot change afterwards, and the ID of the app says who shared it. The documentation says so (FR-060). |
| The team that shares a policy also gets `use` at a lock that took it. The policy returns the data, so one question can show all of it. | Accepted. Sharing gives no access to these locks, but `use` is enough for this. A policy can return only the data of its own version (FR-003, FR-033). |
| The team that runs p2p deletes the hostile app first. Then nobody knows which policies it shared. | Each version remembers the shared policy and the app that shared it, also after their deletion. The master key finds every such lock (FR-060). |
| A team deletes its shared policy, or someone deletes its app, and the locks that use it stop. | No lock changes. A version points to the content of the file, and not to the shared policy (FR-060, FR-063). |
| A shared policy has a mistake. | Every lock that took it goes on with the mistake, also after the deletion of the shared policy. The team that shared it cannot see these locks, and has to tell the team that runs p2p. Each owner then publishes another version (FR-060). This is the price of having no live link. |
| Someone steals the secret of a team that shares policies. | The thief can share more in the name of this team, and can delete what it shares. They cannot change a shared policy or a lock that took it. After the leak the team deletes its app, and its shared policies go with it, so a separate app for sharing makes sense (FR-044, FR-060). |
| An app with `use` recognises the policy of a lock by the names of its unfilled data sets. | Only an app with `read` or more sees these names, and where a version comes from (FR-032). |
| An owner deletes a version because its text must disappear, and the text stays. | It stays as long as another version or a shared policy has exactly the same file (FR-037, FR-063). The data of the version always goes. |

**The publish pass can add versions, and nothing else.** A pipeline uses its credential in every run, so it leaks more easily than a secret that stays in a safe place. With the secret of an owner, a thief could let anyone in and delete the lock.

| What can go wrong | Where it stands |
|---|---|
| A thief with a stolen publish pass publishes a policy that lets everyone in. | It opens nothing. No code names its number, and it is not the current version (FR-062, FR-064). This holds only if the team takes each number from the answer to its own publication. A team that guesses the next number can name the version of the thief. |
| The thief also has an app with `use`, and publishes a policy that returns the data. | Accepted. With a copy of the data of the newest version, they can read that data (FR-062). |
| The thief publishes until the space of every owner is full. | An owner deletes these versions (FR-030, FR-037). Until the app behind the pass loses its access or is deleted, it can happen again. |
| The team wants to stop a stolen publish pass. | The pass ends only with its app (FR-062). A pipeline should therefore have an app of its own, as a second owner. Otherwise the team has to delete the app that is running. In the meantime, another owner can end the access of the app to the lock (FR-033). |
| The thief publishes the team's own policy with old data. The next run of the pipeline hears that this policy is already there, and people who were removed get in. | p2p-m copies only from the newest version, so the thief cannot choose an older one (FR-035). If the thief copies nothing, the data is missing and the block stays closed (FR-034). |
| A pipeline names a fixed version to copy data from. Months later, this brings back people who were removed. | There is no such number any more (FR-035). The newest version can still hold old data if nobody uses it, so an owner should delete such a version. |
| A pipeline still sends a policy that someone deleted on purpose. | It is published again under a new number, which no code names (FR-037). |

**The switch of the current version gives an owner power over other apps, and each app agrees to that in its own code.** Nobody has attacked this switch on paper yet. These rows come from writing its rules, so somebody should still attack them before they are built.

| What can go wrong | Where it stands |
|---|---|
| One mistake of an owner, or the stolen secret of an owner, changes every app that asks for the current version at once. | Accepted. An app that does not want this names a number, and no switch reaches it (FR-064). |
| A thief with a stolen publish or data pass makes a hostile version current. | No pass can switch, and a publication never changes the current version (FR-064). |
| An app forgets to name a version, and follows every switch without knowing it. | A question without a version is an error (FR-001, FR-064). |
| An owner switches to a version whose data is still missing, or deletes the current version. | p2p-m refuses both (FR-064). |
| The new version needs a fact that some apps do not send. | Their blocks stay closed. p2p-m cannot know this before the switch, so the documentation tells owners to look (FR-064). |
| An owner switches back, and a person who was removed only from the newer version gets in again. | Each version keeps its own data, so the documentation warns about it (FR-064). One change can cover all versions with the same contract (FR-039). |
| An owner switches away from a faulty version, and a node still uses it. | Nodes follow with the next bundle, and until then two nodes can differ. A cut-off node keeps the faulty version without a time limit (FR-053, FR-064). The answer names the version that decided. |

## Splitting the work

The project owner wants several subagents to be able to build p2p at the same time. Most trouble in such work comes from two agents that understand a shared format differently, or that change the same file.

**Decision.** The work goes in three steps:

1. **First the forms, by one agent.** The exact formats, texts, and limits stand in `contracts/`, with examples. Then come the declarations of a whole service: every type, every interface, and every answer with its state code, with empty bodies. The program builds, and the code checker accepts it.
2. **Then the bodies, by many agents.** Each lane owns a few folders, and works in a copy of its own. It does not wait for the others, because all declarations are there.
3. **Then somebody else checks each lane.** The second agent reads the contract first, attacks the code, and repairs what is wrong, each time with a test that fails without the repair. One agent puts the copies together, and answers questions about the contracts.

| What you look for | Where it is |
|---|---|
| The lanes, their folders, what they wait for, and which requirement they answer for | [tasks.md](tasks.md) |
| How to start them with ultracode | [workflow.md](workflow.md) |
| The rules for each agent, and the layers of the code | [plan.md](plan.md) |
| Every package of both code repositories | [code-map.md](contracts/code-map.md) |

**What we changed after the first plan**

| First plan | Now | Reason |
|---|---|---|
| Shared Go files with interfaces only | The declarations of the whole service, accepted by the code checker | Some forms that looked right on paper did not pass the checker, such as a module outside of the repository, and a TLS listener that the port gets from outside. A form that all lanes use must be tried first |
| All agents in one folder | One copy for each lane | In Go, a half-written file of one agent stops the tests of every other agent in the same package |
| A maximum of two repairs after a check | The second agent repairs what it finds | It has just understood the mistake. A third agent would have to learn it again |
| All tests on the machine of the agents | Tests on one test machine, with a fixed number of places | The project owner has one machine for runs and tests |

**User Story 1 needs no p2p-m**, so p2p-d and the guard can be finished and shown first. User Stories 2 to 6 follow.

## Input for the plan

None of this is required by the specification. It was the start of the plan. The plan has settled these points in [research.md](research.md) and in the documents in `contracts/`, and they win where they differ.

### Storing data

- p2p-m has no database. The entries of a data set lie in files that are named after their SHA-256, and p2p-m keeps a copy of its state on its own disk ([storage-format.md](contracts/storage-format.md)). No file is about a subject such as users. **Replaced on 2026-12-24:** only the bundle has this form. See [Postgres in place of the own part](#postgres-in-place-of-the-own-part).
- If a data set changes so often that every complete upload is refused, pause the programs that change it, in the order that FR-040 gives.
- A bundle says for each data set whether it was filled. Otherwise an empty one and one that was never filled would look the same (FR-034).
- Every pair of an app and a lock has a counter that goes up when someone ends or lowers the access. It stays after the end of the access. p2p-m notes the counter when a request begins and compares it when it saves the change. It then also notices a right that was taken away and given back in between (FR-045). An app needs no counter, because a deleted app never comes back. **Since 2026-12-24** the row of the access has the number of the change that gave it or last lowered it, and this does the same. It is stricter in one (1) case: an access that somebody gives while the request runs does not count for this request.
- To compare a team's own code with the newest version, use the SHA-256 of the policy file, byte for byte, and a SHA-256 of the contract in the canonical form of [RFC 8785](https://www.rfc-editor.org/rfc/rfc8785.txt). Leave out `optional: false`, because it means the same as nothing. The SHA-256 of one data set's contract in this form also shows which data sets `copy_data` can copy (FR-035).
- Keep the highest version number that each lock has ever had. After a deletion, the versions that are left no longer show it, and p2p-m must not give a number again (FR-035).
- A removal leaves a mark beside the entries for a while, for example 30 days, even if there was no entry to remove. This is how p2p-m recognises a publication that was prepared before the removal. It refuses anything older than it can check. Publishing a version marks all keys of its data sets.
- How a node keeps a data set in memory is under [The form in memory](#the-form-in-memory).

### The form in memory

starlark-go has no store for data. Without a form of our own, every data set would become a Starlark dictionary, and every key, value and entry a small object of its own. With a million entries, Go's garbage collector then has millions of objects to look at, again and again. We compared three forms. All three gave the same answers in 18,000 comparisons.

One data set with a million entries, where the key has two parts and the value is a list of roles:

| Form | Memory for each entry | Time to prepare it | One garbage collection | Time until one changed value is in place |
|---|---|---|---|---|
| Starlark dictionary | 210 bytes | 487 ms | 53 ms | 482 ms |
| Go map with the key as one text | 106 bytes | 139 ms | 20 ms | 281 ms |
| **One block without pointers** | **43 bytes** | **88 ms** | **0.8 ms** | **2.6 ms** |

These are medians from inside one process, on a machine that was also doing other work.

Over HTTP, with the same million entries and two processors for the server, a small test server gave these numbers. Each row with a ratio comes from eight pairs of runs. The ratio is the row divided by the block, with the 95% confidence range.

| What the server keeps | Questions per second | Ratio | Memory of the whole process |
|---|---|---|---|
| Starlark dictionary | 83,668 | 0.87 (0.80 to 0.95) | 498 MB |
| Go map | 91,204 | 0.98 (0.92 to 1.05) | 234 MB |
| **One block** | **95,337** | | **97 MB** |
| The block, compared with itself | 99,181 | 1.01 (0.93 to 1.08) | 95 MB |
| OPA with its fast setting, the same data, and a policy that means the same | 29,614 | 0.32 (0.29 to 0.34) | 1,301 MB |
| OPA with its default setting, in three short runs | about 31,000 | | 480 MB |

- **The block is not faster than the Go map.** It wins because it needs less than half of the memory, and because a changed value is in place about 100 times sooner. Before the runs we had fixed a rule: take the simplest form, unless a more complex one brings 10% more questions per second, makes the slowest answers 25% faster, or needs half of the memory. The other two forms could catch up on changes if every table were split into many parts. The block does not need that.
- **One JSON document is no problem.** The document with these entries has 66 MB. The test server had read it and was ready after 0.3 s with the block, and after 0.8 s with the dictionary. In memory, the block took 43 MB, which is less than the document itself.
- **The slowest answers say little.** They varied too much on this busy machine, even between the block and itself.
- **For the memory of OPA, 480 MB is the fair number.** With these questions, its fast setting was not faster than its default setting.
- **The usual limits apply.** The test server had no encryption and no decision records, and those were off in OPA too. Values that repeat, such as roles, favour every form that stores them once.

The project owner chose the block. We recommend this around it:

- **A data set is three pieces of memory.** One holds the bytes of all keys, sorted. One is an index with a few bits of each key's hash, so that a lookup almost always compares only one key. One says which value belongs to which key, and equal values are kept once. Only that short list of different values has pointers, so there is almost nothing for the garbage collector to look at.
- **The policy sees a table of our own type.** It can only be read. A key of the wrong form makes the policy fail, which FR-009 requires anyway. starlark-go only runs the policy.
- **Changing a value copies only the piece with the values.** A new or a removed key means a new block, which took 88 ms for a million entries. That happens beside the decisions, not in their way.
- **Every policy is compiled when the bundle arrives.** A policy that nobody has asked for yet is then as fast as one that is asked all the time. 20,000 different policies took 1.0 s on four processors and 186 MB. Policies with the same text are compiled once, whatever lock they belong to (FR-063). 20,000 locks with one built-in policy took 0.17 MB.
- **What did not change is used again.** The signed list names the SHA-256 of every file. A node compares it with the list before, downloads and prepares only what is new, and swaps one pointer.
- **Values need a choice for each data set.** Lists of roles repeat, so storing them once is enough. If every entry has an object of its own with four fields, each one takes about 690 bytes as a Starlark dictionary, 190 bytes as a small type that keeps the names of the fields once, and 70 bytes as text. The text has to be read each time a policy asks for it, which took 0.75 microseconds.

What we would not do:

- **No Starlark engine of our own.** Running the policy took 0.7 of the about 20 microseconds of processor time that a question cost over HTTP.
- **No cache of answers.** It would need a way to forget a removed role, and it could save at most those 0.7 microseconds.
- **No special place for policies that are asked often.** They need none. On eight processors, the engine finished a question every 0.41 microseconds when all questions were about one lock, and every 0.59 microseconds when they were about 10,000 locks in turn. What is used most is already in the cache of the processor.

An app can save far more than the engine can. For a page with 50 rows, it can ask once and send the list as a fact. That one question took 20 microseconds in the engine, and it is one request in place of 50.

### Secrets and passes

- A secret holds 256 random bits. A pass is HKDF-SHA256 of the secret with a fixed label, one for the app pass, another for the data pass and a third for the publish pass. p2p-m computes all three when it makes the secret and keeps a digest of each, so a pass works before anybody has used the secret. Go's standard library has HKDF since version 1.24.
- Nodes receive a SHA-256 digest of each app pass and look the digest of a received pass up in a map. Only the master key and the admin secret need a comparison in constant time ([credentials.md](contracts/credentials.md)). p2p-m stores digests of secrets and passes, and never the values.
- A pass must never be a plain SHA-256 of the secret. p2p-m stores exactly that, so a copy of its state would then let a thief ask as every app.
- Making a pass again from the same secret gives the same pass. A stolen one therefore ends only when someone deletes the app (FR-017).
- Secrets and passes carry different prefixes, such as `p2p_as_` for the secret of an app and `p2p_pp_` for a publish pass, so that each service can recognise the wrong kind and refuse it.
- The parts are standard ([RFC 5869](https://www.rfc-editor.org/rfc/rfc5869.txt)). The combination is ours and needs a security review before release.

### Starlark

- Starlark has no memory limit, and its step limit does not see work done inside one operation. A single multiplication can allocate gigabytes. The project owner's other engine solves this by replacing such operators with checked versions before a policy runs, and the same approach can be used here.
- Replacing operators does not cover calls such as `list(range(300000000))`, which took 2.4 GB in our test. Allow only named functions and methods, and count what they build.
- The limits in the specification are starting values. Add one for the total work of all operations together.
- When a policy is loaded, count its work and not its time. A busy node then reaches the same verdict as p2p-m.
- Data must be frozen before policies read it, or one decision could change another's data.
- Texts are compared character by character, so "1000" is less than "500". The documentation should tell authors to declare amounts as numbers. IDs should be texts everywhere, because the caller is always a text.
- Whole numbers in a question should become Starlark integers. As floating-point numbers, IDs above 2^53 would lose digits, and two callers could look the same.
- In the version the project owner's code uses, five methods of `set` crash. Commit 4f4267fb140d fixes that. Step counting changed on 2026-10-05, so step limits must be measured again after an upgrade.
- Before a new release of p2p-d goes live, load every version of the newest bundle with it. Versions can be years old, and nobody can repair one that stops working.
- Give starlark-go no loader, and refuse `load` when the file is parsed, so that the message names the line. Do not hand over its extra modules (FR-009).
- A policy file could define one function, `evaluate(input, data)`, next to the facts it declares.

### Decision path

- A node checks a question in this order: the bundle, the app pass, the form of the question, the lock and whether the app can use it, the version and its policy, the facts. An app that cannot use a lock then learns nothing about its versions. Its questions also do not count towards that lock's limit on simultaneous decisions, which it could otherwise use up.
- A wrong address gives the status 404 too. The answer therefore needs a field that says "version not found".
- Whether a data set is available is decided when the policy reads it, not when it declares it. Otherwise a data set that is missing also stops the questions for which the policy would not have read it.
- The call that returns the output gives `false` and no error when the policy says no. Its name and its example must keep developers from taking "no error" for a yes.
- Read the question straight into Starlark values, look up the lock in Go, and run one function that was compiled beforehand.
- Keep the active bundle in one read-only snapshot and swap it in one step. Decisions then never wait for updates.
- Four layers suit both services: domain, commands, ports, and adapters. An actor style is not needed, because nothing works in the background (FR-065).

### Delivery and storage

- Keep every part of a bundle under its SHA-256 and never change it. A small signed list names the parts that belong to the newest bundle. p2p-m writes the new parts of the bundle first, and this list last. A node reads the list, fetches only the parts it does not have, checks them, and switches over in one step.
- Split large data sets into parts, so that one changed entry means one small download. A 5 MB data set that is replaced as a whole has to reach every node within the time in SC-005.
- Replace the list only if it is still the one that p2p-m last saw. [S3](https://docs.aws.amazon.com/AmazonS3/latest/userguide/conditional-writes.html) and [R2](https://developers.cloudflare.com/r2/api/s3/conditional-operations/) both support this. FR-049 requires it. **Replaced on 2026-12-24:** see [No write with a condition](#no-write-with-a-condition).
- R2 allows only [one write per second](https://developers.cloudflare.com/r2/platform/limits/) to the same object. p2p-m therefore has to put changes that arrive within the same second into one new list, under one number.
- A finished write is visible to every reader at once, both in [S3](https://docs.aws.amazon.com/AmazonS3/latest/userguide/Welcome.html) and in [R2](https://developers.cloudflare.com/r2/reference/consistency/). In R2 this does not hold for a custom domain with caching, so nodes should not read through one.
- Use two buckets, one for bundles and one for what only p2p-m needs. **Replaced on 2026-12-24:** one bucket is enough, because only the bundle is in the storage. In R2, a lasting key that can only read is [limited to buckets](https://developers.cloudflare.com/r2/api/tokens/), not to folders. [Temporary keys](https://developers.cloudflare.com/r2/api/s3/temporary-credentials/) can be limited to folders, but last at most [seven days](https://developers.cloudflare.com/api/resources/r2/subresources/temporary_credentials/methods/create/).
- 100 nodes that look every 5 seconds make about 52 million requests a month. Check the price before settling the interval.
- Before p2p-m puts out a bundle, let it load the finished bundle with the code that a node runs. In June 2025 a policy change with blank fields reached every region of Google Cloud within seconds and [crashed the service that read it](https://status.cloud.google.com/incidents/ow5i3PPK96RduMcb1SsW).
- Decide what a node does if it stops while it loads a bundle. At its next start it fetches the same one, so it could stop again and again.
- Add a small random delay to every look for a newer bundle and to every retry. Otherwise all nodes ask at the same moment after an outage. In the same incident at Google, restarting programs overloaded the systems behind them.
- What p2p-m notes on its host before a change should include the record for the log. p2p-m can then still write it when it completes the change after a crash (FR-048). **Replaced on 2026-12-24:** the record is in the same transaction as the change. The same record can still arrive two times, so give each record an ID.
- If it matters that someone with a key to the storage can read the bundle, encrypt the whole bundle with one key that the nodes hold. More keys would bring nothing, because every node holds everything.
- Name a series after the time when it began, but always make it higher than the last one that p2p-m knows. A wrong clock then cannot make nodes refuse it. The text of a revision can hold the series, a count, and a check value that only p2p-m can make. p2p-m can then refuse revisions from before a restore, and revisions that it never gave. A standalone node can give each loaded bundle its own series too, with a random part, so that two nodes do not use the same number.
- p2p-m counts a change as its own only after the storage has it. Before it writes, it notes on its host what it is about to save and which state of the storage it saw. After a crash it completes the change only if each part of the storage still is in that state or already holds the change (FR-056). When it compares itself with the storage, it should compare the SHA-256 of the state as well as the number. **Replaced on 2026-12-24:** a change is one transaction. See [One lock on one row for all changes](#one-lock-on-one-row-for-all-changes).
- Delete the parts that the newest bundle no longer uses, within the hour that FR-037 allows. Turn off the storage's own versioning, or let it forget old copies within that hour. Otherwise it keeps the entries of deleted versions. A policy file stays as long as a version or a shared policy uses it (FR-063). The bundle needs only the files that versions use. The file of a shared policy that no lock uses is not in the storage.
- Test FR-063 with many locks that use one shared policy. The bundle then has one policy file, and a node has one file on its disk and one compiled program.
- Make IDs random, so that they never repeat, even after data was lost. The numbers of versions are not random, so they need the rule in FR-056.
- When a node starts, let it reserve the disk space for two complete bundles. Whatever fills the disk later then cannot stop it from saving.
- Give "degraded" the same HTTP status as "healthy". Otherwise load balancers would take the node out of traffic.
- p2p-m needs no PostgreSQL. Its own part of the storage and the copy on its disk are enough. **Replaced on 2026-12-24:** they are not enough for several p2p-m. See [Postgres in place of the own part](#postgres-in-place-of-the-own-part).

### Repository layout

- Two repositories, one for each service. Shared code belongs to p2p-d, and p2p-m holds a copy that a check compares. The Go package for apps is a module of its own. The reasons are under "Two repositories".
- The Go package declares Go 1.25.0, because the project owner's current services do. The services themselves use Go 1.26. The code checker does not work with a newer version yet.
- The project owner's code checker accepts both repositories, in its released version 1.0.6.

## p2p-m on Postgres

On 2026-12-23, the project owner asked that several p2p-m can run at the same time, and that they can serve about 100 requests each second. On 2026-12-24, the project owner also asked for normal tables that a person can repair with SQL, and approved the tables. The same day, the project owner approved the three changes to the [constitution](../../.specify/memory/constitution.md) that follow from this, as version 2.0.0. The decisions below replace the older ones that point here. The nodes, the Go package, and the form of the bundle stay as they are. [research.md](research.md#8-postgres) has the measurements. They come from test programs on a real Postgres, and not from the code of p2p-m.

### Postgres in place of the own part

**What.** p2p-m keeps everything in one Postgres database: apps, locks, access, versions, data, and the lines of the log that wait. The own part in the storage, the folder on the host, and the copy of the state in memory are gone. So are the comparison of these copies and the commands `take-over` and `put-back`.

**Why.** The state was in the memory and in a folder of one process, so only one p2p-m could run. While it was down, nobody could take access away. With one database, every p2p-m sees the same state, and none of them needs a folder that survives.

**The other way.** SQLite has the same limit as before, because it needs one process and one disk. Several p2p-m with only the storage between them would need no database. Then each request would have to ask the storage, and the hardest part of p2p-m would stay. Files and Postgres side by side would need every test two times.

**What it costs.** Whoever runs p2p-m must also run a Postgres, with a password, a backup, and outages of its own. The storage no longer holds everything, so a lost database without a backup means a new installation. The nodes go on answering in both cases. Deleted content disappears from every query at once, but the files and the log of Postgres can keep its bytes longer than one hour (FR-037).

### Normal tables, with one row for each entry

**What.** Apps, locks, access, versions, data sets, and entries are normal tables with the names of the API. Each entry of each version is one row, with its key and its value. A person with rights in the database can change them with SQL. Such a change by hand takes the next number like every other change, so the next bundle release brings it to the nodes. It also leaves a line in the log of changes, with the time, the user of the database, the table, and the operation, but never with a value.

**Why.** The project owner wants to repair in production what the API cannot repair. [database.md](contracts/database.md) says what each change by hand causes. Our first design kept the entries in blocks of up to 4,096. Nobody could read them with SQL, and a change by hand would not have reached the nodes. Rows are also faster for small changes. With 16 writers in one data set, a test program made 412 to 486 changes each second with rows, and 121 to 180 with blocks.

**The other way.** The blocks are better for large changes. Several versions could name the same block, so a new version with 1,000,000 copied entries took 2 ms. We gave this up for the repair.

**What it costs.**

- To store 1,000,000 entries takes about 16 seconds. p2p-m does this before the change takes its turn, so other changes do not wait for it.
- The tables cannot check everything. They refuse an unknown lock, a wrong key, and another text in a stored policy file. They do not check an entry against its contract, or a limit. The bundle release checks the contract. One wrong entry that somebody made by hand holds back the bundle for everybody. The health check says so, and the table `bundle_release` names the lock, the version, the data set, and the key.
- After a change by hand of a version, a data set, or an entry, every revision from before is `outdated`. Programs then read their revision again.

### No chain and no signed rows

**What.** p2p-m does not sign its rows, and no row holds a hash of the row before it. p2p-m still signs every bundle (FR-057).

**Why.** A chain cannot tell a repair from an attack. Both are a change that p2p-m did not make. The project owner wants the repair, so the chain would only be in the way. A line in the log says who changed which table by hand.

**The other way.** With signed rows, p2p-m could refuse everything that it did not write. Then nobody could repair a row without the key, and the normal tables would bring nothing. We looked at what others do. In the files that we read of OPA Control Plane, OpenFGA, and SpiceDB, nothing protects the rows against changes.

**What it costs.** Whoever can write into the database can let anyone in, and p2p-m signs the result. Rights on these tables are as strong as the master key. A superuser of the database can also switch the log off.

### The bundle release, at intervals and with a request

**What.** A 200 for a change means that the database has it. The change goes to the nodes with the next bundle release. A bundle release puts everything that changed until then into the storage, as one bundle with the number of the newest change. The scheduler of each p2p-m asks for one every second. Anyone who can reach p2p-m can ask for one over the API with `release_bundle`, and a 200 there means that the storage has every change from before the call. Seven operations can take access away. Their messages end with the sentence `Nodes follow with the next bundle release.`

**Why.** The project owner proposed this, so that 100 requests do not become 100 writes to the storage. A change also no longer fails because the storage is away. It is saved, and goes out later without help. A person who needs certainty asks for the release, and then waits until each node shows its number.

**The other way.** Each answer could wait for the storage, as before. Then each change takes a second or more, and after the commit an error of the storage could no longer mean that nothing changed. A parameter for waiting would need new state codes at many operations. A setting for the interval could only make things slower, so the second is fixed. A secret for `release_bundle` would protect nothing, because everybody who reaches p2p-m can create an app, and this is a change too.

**What it costs.**

- After a 200, the nodes can still let somebody in for some seconds. The limit of ten seconds in SC-005 is harder to keep, because the upload now comes after the answer. On the test machine, a small change reached all of 100 nodes within 6.1 seconds. Before Postgres, it was 5.1. SC-005 asks for 20 nodes since 2026-12-25 ([why](#delivery-is-proven-for-20-nodes)).
- While the storage is away, access that was taken away works on the nodes without a time limit. p2p-m says after 31 seconds that the bundle release is late.
- A large change holds back the smaller ones after it, because one bundle has all changes up to its number.

### p2p-m stops if the storage has another bundle

**What.** Before each bundle release, and otherwise every five seconds, p2p-m looks at the bundle in the storage. If an older bundle of its own is there, p2p-m sends the newest one again. If there is a bundle that this p2p-m did not make, every p2p-m on this database refuses every request, and writes nothing. That is a bundle with a higher number, with the same number and other content, of another installation, or with a wrong signature. p2p-m goes on in two cases. Its own last bundle is there again, or a person deletes the object `root`. In the second case, p2p-m waits for 60 seconds, begins a new series, skips 100 version numbers for every lock, and sends everything again.

**Why.** Such a bundle means that the database is older than the storage, or that another p2p-m writes there. In both cases, access that was taken away could come back to every node. Only a person knows which side is right.

**The other way.** p2p-m could begin a new series by itself, and nobody would have to act. We tried this in a model. After each of 132 restores, the nodes got the older state before anybody could stop it. A copy beside its original began new series without an end.

**What it costs.**

- After a restore of the database, nobody can change anything until a person has acted. The nodes go on.
- If a copy of the database has the same last number as its original, the first one that gets a change goes on, and the other one stops. This can be the wrong one.
- A write to the storage that arrives late can hide a restore. The storage then has the older bundle again before p2p-m looks. In the model this happened in 3 of 177 restores, with 90 seconds between the crash and the start. After a restore, a person must therefore compare the number of p2p-m with the number of a node (FR-056).

### No write with a condition

**What.** p2p-m reads, writes, deletes, and lists objects, and needs nothing else from the storage. It never asks the storage to refuse a write.

**Why.** The project owner wants p2p to work with every storage that speaks S3 in the usual way. Garage v2.6.0, for example, has no conditions. The conditions protected the storage from a second p2p-m, and now the database does this. Only the p2p-m that has locked one row there makes a bundle release. It saves the finished root in the database before it sends it. Every p2p-m that tries again then sends the same bytes, so one number never has two contents.

**The other way.** p2p-m could use conditions where the storage has them. They would only save the seconds after a late write, and every test would have to run in two ways.

**What it costs.** A write that got no answer can arrive late, and put an older root over the newest one. p2p-m finds it with its next look, and repairs it. Until then, a node with an empty disk can take the older bundle, and `release_bundle` can answer 200 although the storage has the older root. Nodes that have the newer bundle refuse the older one.

### A lower limit for changes without replace_all

**What.** A change without `replace_all` can have at most 100,000 entries and keys, and each of them counts one time for every version that the change covers. Before, it was 1,000,000. With `replace_all`, the limit stays at 1,000,000.

**Why.** Postgres needs about 14 µs to store one entry, and every other change waits meanwhile. 100,000 entries take one to two seconds. Without the lower limit, one team could stop all others for 20 seconds with each request.

**The other way.** p2p-m stores the entries of a `replace_all` before the change takes its turn, so nobody waits for them. A change of single entries cannot do this, because it depends on what the change before it left.

**What it costs.** A program with more entries sends several requests, or replaces the whole data set.

### A maximum for keys

**What.** The key of an entry has a maximum of 2,600 bytes, and each of its parts counts eight (8) bytes more. Before, a key had no maximum of its own.

**Why.** The key of the row is also in an index, and Postgres takes at most 2,704 bytes there. The limit counts bytes and not letters, because a Chinese letter has three bytes.

**The other way.** The index could hold a digest of the key in place of the key. Then the table would no longer have the entries in the order of their keys, and a person would have to calculate a digest for each entry that they add by hand.

**What it costs.** p2p-m refuses a longer key. An ID or an email address is far below the limit. The character U+0000 is also refused in keys, names, descriptions, reasons, and metadata, because Postgres cannot store it in a text.

### One lock on one row for all changes

**What.** Each change first locks one row, and takes the next number from it. So all changes of all p2p-m happen one after the other. p2p-m checks the credential, the access, the revision, and the limits after that, against the state of now.

**Why.** A bundle with the number N then has exactly the changes 1 to N. Two requests at the same time cannot both pass the same limit, and an upload that began before an owner took the access away is refused (FR-045). Changes also cannot block each other for ever.

**The other way.** A lock on each lock of p2p would let several changes run at the same time. Then the numbers would not say which changes a bundle has, and each limit over several locks would need a rule of its own.

**What it costs.** The time under this lock sets how many changes are possible for all teams together. With the final tables and without the rules of p2p-m, a test reached 614 small changes each second. The finished p2p-m makes 189. The project owner asked for about 100 requests. A large change makes the others wait: after a replacement of 1,000,000 entries for 0.8 seconds. A person who forgets to end a transaction with SQL stops all changes for 15 seconds, and then Postgres ends it.

### An older release works with newer tables

**What.** Each change of the tables is an SQL file with a number. The files 0001 to 0099 only add something. p2p-m works with every number below the next hundred, also if it does not know the file. From the next hundred on, it refuses every request and asks for an update.

**Why.** After a bad update, a person must be able to go back to the release before. This is also necessary while several p2p-m get their update one after the other.

**The other way.** p2p-m could refuse every number that it does not know. Then the first p2p-m with the new release would stop all others, and nobody could go back without a restore of the database.

**What it costs.** A file inside of a hundred cannot rename or delete a column. Such a change waits for the next hundred, and all p2p-m must then stop for the update.

### No table for access rights of people

**What.** p2p-m has no table with the people who may repair something. Each of them gets a user of their own in the database, with rights on the tables of the content. They can read the counter, the last bundle, and the log, but not change them.

**Why.** p2p has two levels of authority, the secret of an app and the master key. A third one inside p2p-m would need operations, rules, and tests of its own. Postgres already has users and rights, and the name of the user is in the log of changes.

**The other way.** A table with people and their rights would let p2p-m check and show them. Someone with rights in the database could change this table too, so it would protect nothing there.

**What it costs.** The team that runs the database gives these rights and takes them away. p2p-m cannot show who has them. A user with these rights sees and changes the locks of all teams, because the rights do not end at one lock.

### The tables refuse a version number that no bundle can hold

**What.** The highest version of a lock is 9007199254740990, and `next_version` ends one above it. The tables refuse everything higher. The project owner approved these limits on 2026-12-25.

**Why.** Every number in a bundle is at most 9007199254740991, because many programs that read JSON cannot hold a higher one exactly. p2p-m itself never comes near this limit. But one wrong number that a person typed into the database stopped the bundle release of all teams, and the health check did not say where.

**The other way.** p2p-m could look for such a number in each bundle release and name its place, as it does for an entry that does not fit its contract. The changes of all teams would still wait until somebody corrects it.

**What it costs.** A person can still type the highest number that the tables take. p2p-m can then give this one lock no new version until somebody repairs it. `database.md` says how.

### Small differences in the answers

**What.** We sent the same requests to p2p-m before and after this change. Apart from the decisions above, only these answers are different:

- The facts of a policy in the answers about a lock have their fields in the order of the alphabet, and letters such as `<` stand there as they are. The meaning of the JSON is the same, and `show_policy` already gave this form.
- An access that somebody gives while a request already runs does not count for this request. It gets a 403, and the next one passes.
- Bytes that are no UTF-8 in the parameters `search` and `key` give a 400.

**Why.** Programs that read JSON do not see the first difference. The other two are simpler to check in one transaction, and they never let anyone in.

## Delivery is proven for 20 nodes

**What.** SC-005 asks that 20 nodes have a change within ten seconds. Until 2026-12-25 it asked for 100.

**Why.** The project owner does not need 100 nodes, and named no other number. We chose 20, because that is what we tested. Whoever wants that many can measure what is missing with the same test (`-nodes 100`, see [proof/README.md](../../proof/README.md)).

**What we know about 100 nodes.** On the test machine, small changes reached 100 nodes within 6.1 seconds. The replacement of 100,000 entries took 13.3 seconds. This machine has 20 processors, so five nodes shared one of them.

## Not verified

- A time, size or count in the specification is a target until [proof/RESULTS.md](../../proof/RESULTS.md) has a result for it.
- The app pass, the data pass, the publish pass and the signing of bundles have not had a security review.
- Nothing was tested against R2 or S3.
- p2p-m on Postgres was tested only with Postgres in Docker, never with a managed database or in a Kubernetes cluster.
- No existing product that we found combines everything p2p does, as [above](#what-others-call-this-and-who-did-it-before). For the combination, there is no one else's experience to check the design against.
