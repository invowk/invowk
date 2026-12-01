// SPDX-License-Identifier: MPL-2.0
//
// Lock-file identity and ambiguity.
//
// A lock entry's identity is its module_id, or else the prefix of its
// namespace before "@" (older lock files). FindAmbiguousLockedModuleEntries and
// the vendored-module hash evaluation compute that identity independently; the
// golden replay checks that both agree with this model on every small lock.
// The checked property ties to finding F4: a v2.0 lock never leaves an
// identity without a hash, while a v1.0 lock can, and then vendored
// verification returns "unavailable" instead of comparing content.
//
// Correspondence (checked by `scripts/formal.py correspondence`):
//
// | model element | Go symbol | file | binding | abstraction |
// |---|---|---|---|---|
// | identity | LockedModule.IdentityModuleID | pkg/invowkmod/verify.go | TestLockIdentityGoldenVectors | namespace prefix modelled as an optional Id |
// | ambiguousIds | FindAmbiguousLockedModuleEntries | pkg/invowkmod/verify.go | TestLockIdentityGoldenVectors | defensive nil-lock check, slice cloning of LockKeys, and output sort tie-breaking are outside the model |
// | evalCompared (evaluation) | EvaluateVendoredModuleHash | pkg/invowkmod/verify.go | TestLockIdentityGoldenVectors | content hashing abstracted: a single hashed entry is "compared"; nil-module guards and Status/ModuleID fields on missing entries are outside the model |
// | v2Parse | parseLockFile | pkg/invowkmod/lockfile_parser.go | TestParseLockFileCUE, TestParseLockFile_V1PreservesVersionState, TestParseLockFileCUE_RoundTrip, TestLockFileMutationParserErrorContracts | parser fact: v2.0 entries carry module_id and content_hash; CUE syntax parsing, size/version validation, and error wrapping are outside the model |

module LockIdentity

sig Id {}
sig Hash {}
// Each Entry is one lock-file map entry; its key is the entry itself, so keys
// are unique by construction.
sig Entry {
	mid: lone Id,
	nsId: lone Id,
	hash: lone Hash
}
abstract sig Version {}
one sig V1, V2 extends Version {}

one sig Lock {
	version: one Version,
	ambiguous: set Id,
	missing: set Id,
	unhashed: set Id,
	compared: set Id
}

// Parser fact: v2.0 lock files require module_id and content_hash.
pred v2Parse { Lock.version = V2 implies (all e: Entry | some e.mid and some e.hash) }

fun identity[e: Entry]: lone Id { some e.mid implies e.mid else e.nsId }
fun claims[m: Id]: set Entry { { e: Entry | identity[e] = m } }

// Implementation.
fun ambiguousIds: set Id { { m: Id | #claims[m] > 1 } }
pred evalMissing[m: Id] { no claims[m] }
pred evalAmbiguous[m: Id] { #claims[m] > 1 }
pred evalUnhashed[m: Id] { one claims[m] and no claims[m].hash }
pred evalCompared[m: Id] { one claims[m] and some claims[m].hash }

pred noUnhashedIdentity[p: Version] { Lock.version = p implies (no m: Id | evalUnhashed[m]) }

pred noJunk { Hash in Entry.hash }

// Commands live in formal/manifest.toml; scripts/formal.py renders them into a
// staged copy of this model under artifacts/formal/LockIdentity/.
