# CLAUDE.md

DV8 validates Go structs against the directives in their `dv8` field tags. The root package is a thin public API over
`internal/`, which holds the implementation. The `README.md` documents the directives themselves. This file captures the
design rationale that neither the code nor the README shows.

## Commits

- **Do not add a co-author line to commit messages.** Never add a `Co-Authored-By:` trailer, or any other AI
  attribution, to a commit or a pull request description.

## Design rationale

### Directives compile once per type into a plan

`planOf` builds the plan of a type on first use and caches the outcome, including a directive error. Parse a directive's
operand while building the plan and capture it in a step, never while validating a value.

- **Checking a tag and building its plan are the same pass.** Each `compileXxx` function either turns a directive into a
  step or returns `ErrDirective`. Do not add a separate checker: it would have to repeat how directives are routed, and
  wherever the two disagree, a valid tag is rejected or a broken one is silently ignored.
- **A new directive has two homes:** the compile functions of the types that it applies to, and `parseDirective`, which
  serves `ParseTag` and tells an unknown directive from one that is not applicable.
- **Recursive types are why `planner.plan` registers a plan before building its steps.** `isEmpty` reports a plan that
  is still being built as non-empty, since pruning it at that point would drop the validation of the recursive field.
  For the same reason, do not conclude while building that a plan has no `changes`:
  ask `mayChange` when it is executed.
- **Data that points back to itself is validated once per plan.** Only a recursive type can hold such data, so only the
  plans marked `recursive` pay for tracking what they visited. Track what was visited over the whole run, not only along
  the current path: in a tree whose nodes point to their parent, the number of paths grows exponentially.

### A bad tag is an error, never ignored

A directive that is misspelled, malformed or not applicable to the type of its field fails with `ErrDirective`. Ignoring
it would leave the field unvalidated without anyone knowing. For the same reason, reject a directive that parses but
cannot do what it appears to say, such as `val!=NaN`, or a `default` that overflows the type of the field.

The dynamic type of an interface is unknown when its plan is built, so only `notzero` and `notnil` apply to it. DV8
calls the `Validate` method of the value that the interface holds, but does not enforce that value's field tags.

### The status code tells whose fault an error is

Create an error about the data with `errInvalid`, which stamps it `400`. A bug in the program is a `programError`, which
is left at the default `500`, whether it is a bad tag or data that has to be modified but was not passed by reference.
The type is what keeps the status at `500` when a custom `Validate` method returns such an error from a nested call to
DV8. Callers propagate these errors to HTTP responses as they are, so a wrong status blames the wrong party. Wrap errors
with `%w` when prefixing them with the path of the field, because `microbus-io/errors` includes the message of the
wrapped error only for `%w`.

### Values are changed before they are checked

The directives that change a string run in a fixed order, wherever they appear in the tag: `trim`, `default`, then case
folding in tag order. With `default` last, `tolower,default=US` would leave a value that a second validation changes.
Constraints run after all changes and see the value that the caller ends up with, so a default value has to satisfy them
too. `notzero` on a struct or a fixed-size array is checked after its fields or elements, which may set defaults. A
struct's own `Validate` method runs last, so it can rely on its fields being valid.

A change to a value that is not addressable fails rather than being dropped. The error appears only when there is
something to change, so data passed by value validates as long as it needs no changes.

Fields are visited one after the other. If two fields point to the same value, the second one can change it after the
first one has checked it. This is documented rather than prevented, because preventing it takes a second pass over all
the data.

### `Validate` is called on everything that has it, but never on `nil`

- **A method with a pointer receiver is called on a copy if the value is not addressable.** Skipping the call would
  accept invalid data only because it was passed by value. Changes that the method makes to the copy are lost.
- **The plan of a pointer does not make the call,** because the plan of the type that it points to does. Making the call
  in both calls the method twice, and calls it on `nil`. Likewise, a struct leaves a promoted method to the plans of the
  embedded fields on its path, unless none of them can make the call because of an unexported field or a `-`.
- **A method promoted from an embedded pointer that is `nil` is not called.** Reflection does not tell a promoted method
  from one that the struct declares, so `declaresValidate` looks for the `<autogenerated>` wrapper that the compiler
  creates for a promoted method. If in doubt, make the call: a panic is better than silently skipping the struct's own
  validation. `TestGraph_NilValidators` pins both cases.
- **A method of an unexported field is not called,** because Go does not allow it through reflection. Constraints on
  unexported fields work, except on `time.Time`, and a directive that has to change an unexported field fails with a
  `500`.

### Routing is limited to one step

`on` and `delegate` route the directives set on a struct to one direct field. More than one destination, `on` together
with `delegate`, a promoted field, a second step, and `on` prefixed by `each` or `key` are all an `ErrDirective`. Do not
widen this without a real use for it: each combination interacts with defaults, `notnil`, containers and merging, and a
custom `Validate` method covers the same need. `each notzero` on a `[]Key` is not a second step, since it sets `notzero`
on each `Key`, which then routes it once.

The routed directives are merged with those that the field declares, routed ones first, and the field gets a single
plan. Do not run them as two plans, one after the other: a routed constraint would then pass on a value that the field's
own `tolower` changes afterwards, and `Validate` would return success with an invalid value.
`TestStruct_RoutedConstraintsAfterMutations` pins this.

### On a pointer, `nil` means "not provided"

- `default` on a pointer to a scalar replaces only `nil`. A pointer to a zero value is an explicit zero and is kept.
- `val`, `len` and the other constraints are skipped for `nil`. Requiring a value is the job of `notnil` or `notzero`.
- `notnil` accepts a pointer to a zero value, and `notzero` does not. The pointer therefore keeps `notnil` to itself, or
  a pointer to a `nil` slice would fail. The exception is a pointer to a struct that routes `notnil` to a field that can
  be `nil`.
- A `nil` pointer to a struct is never allocated, even when `on` or `delegate` routes a `default` to one of its fields.
  Allocating the struct would turn an optional struct into one that is always present.

### Directives on a container apply to the container

`len` and `notzero` on a slice or a map are about the slice or the map. Only the `each` and `key` prefixes reach the
elements and the keys, so that a tag never leaves in doubt which of them it constrains.

- **Map keys are read-only.** A directive that would change a key, also when it is on a field of the key's type, is an
  `ErrDirective`. Changing a key means moving its entry, and two keys that become equal, or a key that becomes
  unhashable, then lose data or panic. What a key points to is not part of the key and can be changed.
- **Map values are written back only if their plan may change them.** Values are not addressable, so `compileMap`
  changes a copy and stores it. `plan.mayChange` decides ahead of time, from the directives, from `Validate` methods
  with a pointer receiver, and from what an interface holds. Do not decide by comparing the value before and after:
  functions
  and `NaN` do not compare, and a check of 100 values of type `[4096]byte` took 4.1 ms with a comparison and 67 µs without.
- **A map nested in another map is changed in place,** without writing the entry of the outer map. The inner map is not
  addressable, so `run.inMap` tells it that it was reached through a map that can be written to.
- **Writing even the same value is a data race** with a program that reads the map while DV8 validates it, so a plan
  that only checks must never write. `TestRouting_MapIsNotWritten` pins this when it runs with the race detector.
- **An entry whose key contains `NaN` can be checked but not changed.** Such a key does not equal itself, so writing the
  entry back would add another entry to the caller's map. The error is returned if the value may change, before anything
  is run on it.

### `NaN` satisfies a constraint only if the comparison is true

A `val` constraint on a float holds only if its comparison is true, following Go and IEEE 754. `NaN` therefore fails
`<`, `<=`, `>`, `>=` and `==`, and satisfies `!=`.

- **Write a float check as the negated constraint,** `!(f >= bound)`, and never as the opposite comparison, `f < bound`.
  All ordered comparisons with `NaN` are false, so the opposite comparison lets `NaN` through every range.
  `TestFloat_NaN` pins this. The other types have no unordered values, so either form is correct for them.
- **`NaN` is accepted where nothing constrains it.** Some data uses it to mean "missing", and DV8 enforces only what the
  tag asks for. `NaN` is not the zero value, so it satisfies `notzero` and is not replaced by `default`.
- **`NaN` as the bound of a `val` directive is an `ErrDirective`.** `val>=NaN` would reject every value, and `val!=NaN`
  would reject none while looking like a check for `NaN`.
- **There is no directive for rejecting `NaN`,** because infinite bounds already express it: `val>=-Inf` accepts any
  number but `NaN`, and `val>-Inf,val<Inf` accepts only finite numbers.
- **Bounds on a `float32` are rounded to `float32` first.** `float32(0.1)` is greater than `float64(0.1)`, so without
  the rounding, `val<=0.1` rejects a field that is set to `0.1`.

## Documentation conventions

Every piece of prose is written for one of two readers. Know which before you write.

- **Developers and coding agents that use DV8** read the `README.md`, the release notes and the godoc of the root
  package. Write these about the public API: what it does, when to use it, and what it guarantees. Do not name
  unexported identifiers, `internal/`, source files or internal mechanics, which that reader cannot see.
- **The coding agent that works on DV8** reads this file and the comments under `internal/`. These may name internals
  freely.

The following rules apply to both:

- **This file is an overview of the design and the rationale the code does not show.** Be selective: a sentence earns
  its place by telling the reader something they could not get from reading the code.
- **Comments explain the API, not the rationale.** A comment on a function, type or field describes what it is and how
  to use it. Default to one short sentence, do not restate what well-named identifiers already convey, and do not refer
  to the task, caller or fix that prompted it. A comment inside a function may warn of a trap at that line.
- **One explanation per invariant.** Say a thing once, in the place that owns it. When a change touches an invariant
  explained in more than one place, fold the copies together in the same commit. Copies drift until they contradict each
  other.
- **Describe what is, never what changed.** Do not write "X used to be Y", "this replaced Z" or "no longer". Git holds
  the history, and prose that retells it is wrong after the next change. Release notes are the exception, since their
  job is to describe changes.
- **Record the footgun, not the change.** A rejected or removed design earns a place only when it is a trap the next
  person would walk into, written as a standing constraint with its evidence. The test is whether a reader who never saw
  the old code could act on the sentence.
- **No prose refers to anything not checked in.** Uncommitted working documents, their item numbers, review findings and
  conversations are invisible to every later reader. Cite the failure mode, the number or the measurement itself.
- **No unmeasured performance claims.** Do not call something fast or cheap without a measurement, and give the
  measurement when you make the claim.
- **A rename or removal updates the prose that names it,** since the compiler does not read prose.
- **Use `//` for short, single-paragraph comments.** Switch to `/* */` block comments only when the comment spans
  multiple paragraphs or contains an example.
- **No trailing period on short one-liner inline comments.** Godoc comments on declarations, and any comment that is a
  complete sentence, keep their terminal punctuation.

## Writing prose

Write as one experienced engineer explaining something to another: plainly and precisely, without dumbing it down. The
baseline is the [Google developer documentation style guide](https://developers.google.com/style). Address the reader as
"you", use the active voice and the present tense, and put a condition before the instruction that depends on it. Keep
the technical terms that the reader knows, and replace those that come from the implementation with what they mean to
the reader.

This applies in full to the `README.md`, the release notes and the godoc of exported identifiers. This file and the
comments under `internal/` can be denser, but are held to the three habits below as well.

### Three habits that make prose cryptic

A sentence that has to be read twice usually has one of these. When editing, fix that sentence and leave alone the ones
that read well.

- **Qualifiers piled up at the end.** Work each one into the sentence where it belongs, or give it a sentence of its
  own.
  - No: "A default is applied to a pointer when `nil`, also when nested in an array, provided it is to a scalar."
  - Yes: "If a pointer to a scalar is `nil`, `default` fills it in. To reach the pointers inside an array, use `each
    default`."
- **"It", "one" or "that" with nothing clear to point to.** Repeat the noun instead.
  - No: "`notzero` checks both, so one that is zero fails it."
  - Yes: "`notzero` also checks the value that the pointer points to, so a pointer to `0` fails."
- **A consequence left for the reader to work out.** Say what happens, and to whom.
  - No: "Constraints are skipped on `nil`."
  - Yes: "Constraints are skipped on `nil`, so an optional field passes validation when the caller leaves it out."

Do not fix these by chopping the text into a string of short rules, as in "If this, do this. This does that, except if
this", which reads like a program rather than an explanation. Let sentences connect cause and effect, and do not explain
what the reader already knows.

When you reword a technical claim, check against the code that it still says who it applies to, when it applies, what
happens by itself, and what the reader has to do. Keep defaults, exceptions and what happens on failure. A plainer
sentence easily becomes an absolute one, such as "every pointer needs X" when only some do. If one document summarizes
another, check that the two agree.

### Conventions

These win over the style guide where the two differ:

- **No em-dashes.** Use a comma, a period or a colon.
- **Link text is a description, not a path.** The display text of a link describes what the reader will find there.
- **No link-stuffing.** Weave a link into a sentence that advances the reader's understanding. If a sentence's only
  function is to announce another document, delete the sentence.
- **Wrap lines at 120 characters, not 80.** Long lines are fine when they aid readability, such as a table row or a URL.
