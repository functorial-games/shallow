# Yenta conversational engine attempt

## Consent at the session boundary

For each fictional session the two explicit permissions govern discussion
and retention. A model request requires both. When either is absent, the
transport still needs session identity and permission flags to return a
withdrawal receipt. All substantive context stays out of that projection.
An unsent proposal links one source session to a list of destinations.
Withdrawal at either end revokes affected pending drafts. Reopening a
session must never restore the old approval. A new account in a solo
source requires fresh approval of pending wording, irrespective of meaning.
These are journal transitions and replay checks, with no text classifier
or erasure of audit history. The holder must still be able to revoke a
delivered disclosure while discussion is off.

## Purpose and type sketch

Implement a fictional conversational prototype that preserves attributed reports,
revisable interpretations, contextual audiences and exact approved retellings.
The core uses indexed identifiers for people, sessions, evidence, hypotheses,
plans, proposals and agreements. A single checked state owns pure transitions;
effects remain at the command/store/model boundary. Records are not predictions
or psychological measures.

Central operations: project a session's permitted context; accept a grounded
turn plan; withdraw a hypothesis and transitive dependents; approve and deliver
an exact proposal revision; confirm an agreement as a named participant.
Errors leave state unchanged. Retrying a successful operation must not repeat
its visible effect. Evidence remains attributed and corrections never erase
another speaker's testimony. A private change must leave other sessions' model
requests byte-identical.

Effects: UTF-8 command and model-request files, atomic journal snapshots,
external Flexible Pipes command/model stages. Only synthetic data may be used.
Runtime and serialization validation cannot establish arbitrary model entailment.

## Implementation and verification

Language: canonical Idriç, Text/Data.Text, Number, Unicode arrows and equality.
Backend and exact compiler invocation are recorded after actual execution below.
The inherited replay is repaired independently before the reusable core is
qualified. There is no generated-C, RefC, Java or Gradle fallback.

## Observed execution

The compiler used was the existing canonical material executable reporting
`2bce7677f513d711875e978bd6f5ad28b9e54d58`, with Chez backend. Its compiler
`.so` SHA-256 is `2e1fd91e9e3c254428c8cf135e56b4d964114bbea53e10a70fa15d3c81051e72`.
A canonical source checkout at that revision was read for syntax and style;
this work did not rebuild that compiler material from source.

The package builds through `idris2 --build yente-conversation.ipkg`. The actual
Linux build used prelude/base/contrib TTC libraries, Chez, and the compiler's
support and support/c directories through `IDRIS2_PATH`, `CHEZ`, `IDRIS2_DATA`
and `IDRIS2_LIBS`. The executable was then run, not inferred from compiler exit
status. The precise build recipe is also in the hosted qualification workflow.

The original eight-case replay and its five hostile controls passed after
flattening a layout-sensitive lambda and declaring the file-IO entrypoint
`covering`. The new independently owned ai-ci process oracle passed against
the compiled conversation executable. It exercises novel identifiers, source
kinds, transitive corrections and restart, authorization, exact agreement
confirmations, disclosure editing/revocation, two-world model-request equality,
recorded-response admission, stale request refusal, corrupt recovery refusal,
and explicit event retry identities.

A later replay review exposed a cached-wording defect: retrying an event-wrapped
reply could repeat text after its supporting evidence was withdrawn. Reply
retries now emit only an opaque receipt, and read operations cannot be cached as
events. Independent cases exercise both correction and revocation before a
retry, check no duplicate history, and require wrapped reads to leave the journal
unchanged. The earlier implementation is deliberately rejected by these cases.

The Store boundary additionally executed thirteen hostile/roundtrip controls,
including strict UTF-8 rejection, checked flush/close, lock refusal and failed
replacement preserving committed bytes. These supplemental probes are not a
production storage qualification.

## First exposed language boundary

No missing Idriç capability required a fallback for the core. Linux journal
replacement uses a narrow declared libc `rename`/`fflush`/`fclose` boundary.
Two compiler failure modes were observed: layout errors can occur in multiline
`do`/`if` expressions, and a missing support directory can print an internal
build error while the compiler returns zero. The app source was corrected and
an existing compiler library path supplied. A future compiler change should
make a missing support file return nonzero and prove artifact creation before
reporting a successful build. This is a compiler-shaped acceptance requirement,
not an app fallback.

Fresh model inference, automated natural-language interpretation, subjective
voice quality, production private storage, deployment and physical-device
behavior remain unqualified. Recorded responses are explicitly authored
fictional material, not observations of a real provider call.

## Person-model mock

The private intake session owns an open set of dimension IDs for its participant.
An optional name and tags describe a dimension. A keyed, tentative note links it
to evidence and can carry a possibly unbounded real interval with integer
endpoints. Several readings may coexist. A spoken answer has no operation that
turns it into a measured coordinate. A finite integer covector maps the current
box to an interval. Missing bounds propagate through nonzero coefficients.

A reply points to a delivered question in the same intake. Neighbours are
derived from delivery order. A source review records its reason and the prior
accounts it affects, withdraws dependent interpretations and queues inquiry
again. The existing journal replays all mutations. Model-request projection and
recipient-specific disclosure remain separate operations.

The person-model extension compiled and ran on Linux x86-64 with the pinned
Idriç source at `2bce7677f513d711875e978bd6f5ad28b9e54d58` and Chez.
The 52-command fictional fixture matched its expected transcript across a
process restart. The recipient's request remained byte-identical through a
source review. Additional local checks exercised stale request refusal, exact
reply retry, correction of the review basis, an independent second intake, and
a projection over a 1,024-dimension registry. The checked Ithon presentation
adapter decoded the private before/after requests. The inherited Flexible Pipes
conversation job and its pinned independent ai-ci observer passed locally.
The new fixture is deterministic mock coverage. Interpretation, note attachment
and source review are supplied decisions in this exercise.

## Preserving what a reply answered

A delivered question can explain a person's answer long after that turn is
ineligible for redelivery. Record which evidence and hypothesis keys were
available when composing each turn. A correction or withdrawal in the same
session invalidates the plan for recovery. Keep an answered question only
as historical context when none of the withdrawn material was available to
it. This conservative check includes uncited material. A later withdrawal
can still remove that history from the next request. A corrected answer
inherits the original question link, while the audit retains the prior reply.

Pending drafts lack complete evidence dependencies. Withdraw unsent drafts
from affected source sessions and require a fresh revision and approval.
Keep deliveries already made in the historical record. These are pure
`State → State` changes derived on journal replay, with no new I/O or
command syntax. Verify with paired earlier questions, a later unrelated
correction, withdrawal of an exposed source, and a pending disclosure
across restart. The qualification workflow supplies execution evidence.

The pinned Idriç compiler at 2bce7677f513d711875e978bd6f5ad28b9e54d58
built this revision with the Chez backend and the package command above on
Linux x86-64. Explicit record types and a ReplyLink constructor fixed two
ambiguous updates. The independent ai-ci executable from revision
59cfce17ddae1178519efccf6792a3fea4d344cc passed its 124 checks against
the rebuilt executable and the family fixture. Separate local replays
preserved an unexposed question, retired it after a correction to its premise,
rejected stale drafts, refused a withdrawn model request and confirmed that
repeating a revocation preserves a later independent delivery.
