// SPDX-License-Identifier: Apache-2.0

// Package evidencebook is the store core, which lives in capsule-evidence
// (github.com/action-state-group/capsule-evidence/go/store): this package
// re-exports it so that this repository's packages and existing importers keep
// their import path. A change to the store is made there; evidencebook then
// moves its pin and adds any new name here.
//
// facade.go is the whole package.
package evidencebook

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/agent-action-capsule/go/standardhistory"
	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-evidence/go/artifact"
	store "github.com/action-state-group/capsule-evidence/go/store"
)

// Types of store.
type (
	A2AOptions                   = store.A2AOptions
	A2ARequest                   = store.A2ARequest
	A2AResponse                  = store.A2AResponse
	A2AServer                    = store.A2AServer
	AbsenceRecord                = store.AbsenceRecord
	AbsenceWindow                = store.AbsenceWindow
	AfterReceiveProfile          = store.AfterReceiveProfile
	Anchor                       = store.Anchor
	AnsweredStatement            = store.AnsweredStatement
	ArtifactStore                = store.ArtifactStore
	AskOutcome                   = store.AskOutcome
	AskedExchange                = store.AskedExchange
	AskedHalf                    = store.AskedHalf
	AskedRecord                  = store.AskedRecord
	AskedReport                  = store.AskedReport
	AskedResult                  = store.AskedResult
	AskedState                   = store.AskedState
	AskedVerdict                 = store.AskedVerdict
	Audience                     = store.Audience
	AudienceFact                 = store.AudienceFact
	AuthenticatedIndex           = store.AuthenticatedIndex
	BatchEntry                   = store.BatchEntry
	BeforeStampProvider          = store.BeforeStampProvider
	Book                         = store.Book
	BookCloseStatement           = store.BookCloseStatement
	BookEvidence                 = store.BookEvidence
	BookFact                     = store.BookFact
	BookFactEvidence             = store.BookFactEvidence
	BookStatusProvider           = store.BookStatusProvider
	BookSuccessor                = store.BookSuccessor
	Bundle                       = store.Bundle
	BundleCheckpoint             = store.BundleCheckpoint
	BundleClaims                 = store.BundleClaims
	BundleDiff                   = store.BundleDiff
	BundleRequest                = store.BundleRequest
	CLLSubstrate                 = store.CLLSubstrate
	Cadence                      = store.Cadence
	CadenceConfig                = store.CadenceConfig
	CadenceLog                   = store.CadenceLog
	CadenceTick                  = store.CadenceTick
	Candidates                   = store.Candidates
	CapsuleSealer                = store.CapsuleSealer
	CardRegisteredReport         = store.CardRegisteredReport
	CardStatementRegistrar       = store.CardStatementRegistrar
	ChainBoundary                = store.ChainBoundary
	ChainDeal                    = store.ChainDeal
	ChainFinding                 = store.ChainFinding
	ChainPredecessor             = store.ChainPredecessor
	ChainTail                    = store.ChainTail
	ChainWindow                  = store.ChainWindow
	Checkpoint                   = store.Checkpoint
	CloseInput                   = store.CloseInput
	ClosePeriod                  = store.ClosePeriod
	CloseReconcile               = store.CloseReconcile
	CloseStatement               = store.CloseStatement
	CloseStatus                  = store.CloseStatus
	CommittedLog                 = store.CommittedLog
	Comparator                   = store.Comparator
	CompletenessCertificate      = store.CompletenessCertificate
	Config                       = store.Config
	ConsistencyEvidence          = store.ConsistencyEvidence
	ContentCheck                 = store.ContentCheck
	ContentVerdict               = store.ContentVerdict
	Correlation                  = store.Correlation
	CountedPrefix                = store.CountedPrefix
	Coverage                     = store.Coverage
	CoverageGiven                = store.CoverageGiven
	CoverageOptions              = store.CoverageOptions
	DealCoverage                 = store.DealCoverage
	DealHalf                     = store.DealHalf
	DealMapping                  = store.DealMapping
	DealReconcile                = store.DealReconcile
	DealReconcileInput           = store.DealReconcileInput
	DealReconcileResult          = store.DealReconcileResult
	DerivationDefinition         = store.DerivationDefinition
	DerivedInputs                = store.DerivedInputs
	DerivedRecord                = store.DerivedRecord
	DisclosurePack               = store.DisclosurePack
	DisclosurePolicy             = store.DisclosurePolicy
	DisclosureStatement          = store.DisclosureStatement
	DiscoveryIndex               = store.DiscoveryIndex
	DoctorFinding                = store.DoctorFinding
	DoctorOptions                = store.DoctorOptions
	DoctorTransport              = store.DoctorTransport
	DoctorWitness                = store.DoctorWitness
	EarlierDefinitions           = store.EarlierDefinitions
	EarlierReading               = store.EarlierReading
	Ed25519Signer                = store.Ed25519Signer
	Entry                        = store.Entry
	Envelope                     = store.Envelope
	EpistemicType                = store.EpistemicType
	Evidence                     = store.Evidence
	EvidenceRef                  = store.EvidenceRef
	EvidenceRequest              = store.EvidenceRequest
	ExchangeState                = store.ExchangeState
	FactInput                    = store.FactInput
	FactOpening                  = store.FactOpening
	FileStore                    = store.FileStore
	Filter                       = store.Filter
	ForeignRecord                = store.ForeignRecord
	FormatSwitch                 = store.FormatSwitch
	Freshness                    = store.Freshness
	Half                         = store.Half
	HalfMapping                  = store.HalfMapping
	HalfSet                      = store.HalfSet
	Handover                     = store.Handover
	HandoverCheckpoint           = store.HandoverCheckpoint
	HandoverConsistency          = store.HandoverConsistency
	HandoverDocument             = store.HandoverDocument
	HandoverLatest               = store.HandoverLatest
	HandoverResult               = store.HandoverResult
	HandoverTie                  = store.HandoverTie
	HandoverTimes                = store.HandoverTimes
	Header                       = store.Header
	HeldBundleStatement          = store.HeldBundleStatement
	HeldCopy                     = store.HeldCopy
	HeldLock                     = store.HeldLock
	HeldProof                    = store.HeldProof
	HeldRecord                   = store.HeldRecord
	HostChain                    = store.HostChain
	HostChainCOSE                = store.HostChainCOSE
	HostChainFinding             = store.HostChainFinding
	HostChainHead                = store.HostChainHead
	HostChainParent              = store.HostChainParent
	HostLog                      = store.HostLog
	HostLogStores                = store.HostLogStores
	HostMemberProof              = store.HostMemberProof
	HostRequest                  = store.HostRequest
	HostTickResult               = store.HostTickResult
	InclusionEvidence            = store.InclusionEvidence
	IndexRoot                    = store.IndexRoot
	IntervalEvidence             = store.IntervalEvidence
	JournalReader                = store.JournalReader
	JournalStatus                = store.JournalStatus
	JudgedRow                    = store.JudgedRow
	KeyRangeAnswer               = store.KeyRangeAnswer
	KeyRangeProof                = store.KeyRangeProof
	LeafProof                    = store.LeafProof
	LegacyCadence                = store.LegacyCadence
	LegacyCloseStatement         = store.LegacyCloseStatement
	LegacyLog                    = store.LegacyLog
	LifecycleStatement           = store.LifecycleStatement
	Link                         = store.Link
	LinkType                     = store.LinkType
	LinkValue                    = store.LinkValue
	LogCoordinates               = store.LogCoordinates
	LoggedSize                   = store.LoggedSize
	MCPOptions                   = store.MCPOptions
	MCPServer                    = store.MCPServer
	MMRInclusion                 = store.MMRInclusion
	ManifestOptions              = store.ManifestOptions
	MaterialRecord               = store.MaterialRecord
	Membership                   = store.Membership
	Message                      = store.Message
	Opening                      = store.Opening
	OperationalIndex             = store.OperationalIndex
	PackBudget                   = store.PackBudget
	PackTier                     = store.PackTier
	PackTiers                    = store.PackTiers
	PairResult                   = store.PairResult
	PayloadsMode                 = store.PayloadsMode
	PeerRecord                   = store.PeerRecord
	Placement                    = store.Placement
	PolicyChange                 = store.PolicyChange
	PolicyCheckInput             = store.PolicyCheckInput
	PolicyCheckResult            = store.PolicyCheckResult
	PolicyCheckpointProof        = store.PolicyCheckpointProof
	PolicyEvidence               = store.PolicyEvidence
	PolicyMismatchFinding        = store.PolicyMismatchFinding
	PolicyRecordProof            = store.PolicyRecordProof
	PolicyStep                   = store.PolicyStep
	ProofOutcome                 = store.ProofOutcome
	PushA2AServer                = store.PushA2AServer
	PushMCPServer                = store.PushMCPServer
	RangeWitness                 = store.RangeWitness
	Receipt                      = store.Receipt
	ReceiveBounds                = store.ReceiveBounds
	ReceiveChanges               = store.ReceiveChanges
	ReceiveConfig                = store.ReceiveConfig
	ReceiveProfile               = store.ReceiveProfile
	ReceiveResult                = store.ReceiveResult
	ReceivedPosition             = store.ReceivedPosition
	ReceivedRecord               = store.ReceivedRecord
	ReconcileBody                = store.ReconcileBody
	ReconcileClaim               = store.ReconcileClaim
	ReconcileInput               = store.ReconcileInput
	Reconciliation               = store.Reconciliation
	Record                       = store.Record
	RecordOutcome                = store.RecordOutcome
	RecordSource                 = store.RecordSource
	Refusal                      = store.Refusal
	Registrar                    = store.Registrar
	Reply                        = store.Reply
	Report                       = store.Report
	ReportCoverage               = store.ReportCoverage
	ReportOptions                = store.ReportOptions
	Reproduction                 = store.Reproduction
	RequestLimiter               = store.RequestLimiter
	RequestStatement             = store.RequestStatement
	RespondOptions               = store.RespondOptions
	ResponderKeys                = store.ResponderKeys
	ResponderPolicy              = store.ResponderPolicy
	ResponseStatement            = store.ResponseStatement
	ResultAggregate              = store.ResultAggregate
	ResultPeriod                 = store.ResultPeriod
	ResultPresentation           = store.ResultPresentation
	ResultTallies                = store.ResultTallies
	RetainedPolicy               = store.RetainedPolicy
	RetentionState               = store.RetentionState
	SCITTReceiptSubstrate        = store.SCITTReceiptSubstrate
	SQLiteIndex                  = store.SQLiteIndex
	SentCapsule                  = store.SentCapsule
	SentRequest                  = store.SentRequest
	SeqRun                       = store.SeqRun
	SetCompleteness              = store.SetCompleteness
	SettingRow                   = store.SettingRow
	SharePolicy                  = store.SharePolicy
	Shelf                        = store.Shelf
	ShelfConfig                  = store.ShelfConfig
	ShelfRecord                  = store.ShelfRecord
	ShelfRecords                 = store.ShelfRecords
	Signer                       = store.Signer
	SortedMerkleIndex            = store.SortedMerkleIndex
	StampBatch                   = store.StampBatch
	StampEntry                   = store.StampEntry
	StampHost                    = store.StampHost
	StampHostConfig              = store.StampHostConfig
	StampProof                   = store.StampProof
	StampStatusProvider          = store.StampStatusProvider
	StandardHistoryAnchor        = store.StandardHistoryAnchor
	StandardHistoryBundleRequest = store.StandardHistoryBundleRequest
	StandardHistoryCheck         = store.StandardHistoryCheck
	StandardHistoryMaterial      = store.StandardHistoryMaterial
	StandardHistorySource        = store.StandardHistorySource
	Staple                       = store.Staple
	StapleCheck                  = store.StapleCheck
	StatusInput                  = store.StatusInput
	StatusProvider               = store.StatusProvider
	Store                        = store.Store
	StoredRecord                 = store.StoredRecord
	Subject                      = store.Subject
	SubjectBundle                = store.SubjectBundle
	SubjectBundleRequest         = store.SubjectBundleRequest
	SubjectCloseStatement        = store.SubjectCloseStatement
	SubjectExtension             = store.SubjectExtension
	SubjectKind                  = store.SubjectKind
	SubjectProjection            = store.SubjectProjection
	SubjectRootStatement         = store.SubjectRootStatement
	Substrate                    = store.Substrate
	SubstrateEntry               = store.SubstrateEntry
	SubstrateInfo                = store.SubstrateInfo
	Tallies                      = store.Tallies
	TickLeaf                     = store.TickLeaf
	TickLeaves                   = store.TickLeaves
	TickResult                   = store.TickResult
	TimeMarker                   = store.TimeMarker
	TokenIndex                   = store.TokenIndex
	UnavailableError             = store.UnavailableError
	VerificationEntry            = store.VerificationEntry
	VerifiedBundle               = store.VerifiedBundle
	VerifiedStampProof           = store.VerifiedStampProof
	VerifiedSubject              = store.VerifiedSubject
	VerifiedWindow               = store.VerifiedWindow
	VerifyChainOptions           = store.VerifyChainOptions
	Window                       = store.Window
	WindowChain                  = store.WindowChain
	WindowChainOptions           = store.WindowChainOptions
	WindowChainStatement         = store.WindowChainStatement
	WindowCloseStatement         = store.WindowCloseStatement
	WindowInputs                 = store.WindowInputs
	WindowLimiter                = store.WindowLimiter
	WindowOpenStatement          = store.WindowOpenStatement
	WindowPeriod                 = store.WindowPeriod
	WindowPlaceStatement         = store.WindowPlaceStatement
	WindowPolicy                 = store.WindowPolicy
	WindowState                  = store.WindowState
	WindowTree                   = store.WindowTree
	WithheldItem                 = store.WithheldItem
	WitnessCheck                 = store.WitnessCheck
	WitnessReceipt               = store.WitnessReceipt
	WitnessRow                   = store.WitnessRow
)

// Constants of store.
const (
	A2AExtensionURI                     = store.A2AExtensionURI
	A2AProtocolBinding                  = store.A2AProtocolBinding
	A2AProtocolVersion                  = store.A2AProtocolVersion
	A2APushExtensionURI                 = store.A2APushExtensionURI
	AOnly                               = store.AOnly
	Acknowledges                        = store.Acknowledges
	Adjudicates                         = store.Adjudicates
	Adjudication                        = store.Adjudication
	Agree                               = store.Agree
	Agreed                              = store.Agreed
	Amends                              = store.Amends
	AskAbsent                           = store.AskAbsent
	AskAnswered                         = store.AskAnswered
	AskFailed                           = store.AskFailed
	AskRefused                          = store.AskRefused
	AskedInconclusive                   = store.AskedInconclusive
	AskedLogged                         = store.AskedLogged
	AskedOmitted                        = store.AskedOmitted
	AskedRefused                        = store.AskedRefused
	AskedUnresolved                     = store.AskedUnresolved
	AudienceAdjudicator                 = store.AudienceAdjudicator
	AudienceAsker                       = store.AudienceAsker
	AudienceAuditor                     = store.AudienceAuditor
	AudienceChosenReader                = store.AudienceChosenReader
	AudienceCounterparty                = store.AudienceCounterparty
	AudienceOwner                       = store.AudienceOwner
	Available                           = store.Available
	BOnly                               = store.BOnly
	BindingA2A                          = store.BindingA2A
	BindingHTTP                         = store.BindingHTTP
	BindingMCP                          = store.BindingMCP
	BindingStream                       = store.BindingStream
	BookCloseVersion                    = store.BookCloseVersion
	CadenceDepth                        = store.CadenceDepth
	CadenceExtension                    = store.CadenceExtension
	Cites                               = store.Cites
	CloseRecordVersion                  = store.CloseRecordVersion
	Closes                              = store.Closes
	CommitAlgNonce256                   = store.CommitAlgNonce256
	Conflicting                         = store.Conflicting
	Contested                           = store.Contested
	DealReconcileContractRef            = store.DealReconcileContractRef
	DefaultClosureDepth                 = store.DefaultClosureDepth
	DefaultDeveloper                    = store.DefaultDeveloper
	DefaultHistoryWindow                = store.DefaultHistoryWindow
	DefaultMaxAnswerItems               = store.DefaultMaxAnswerItems
	DefaultMaxRequestBytes              = store.DefaultMaxRequestBytes
	DefaultPolicyName                   = store.DefaultPolicyName
	Deleted                             = store.Deleted
	DerivationHistoryCard               = store.DerivationHistoryCard
	DerivationHistoryCard2              = store.DerivationHistoryCard2
	DerivationStandardHistory           = store.DerivationStandardHistory
	DerivationStandardHistory3          = store.DerivationStandardHistory3
	DerivationSubjectBundle             = store.DerivationSubjectBundle
	DerivedMetric                       = store.DerivedMetric
	Disagree                            = store.Disagree
	Disputes                            = store.Disputes
	DoctorAsSigned                      = store.DoctorAsSigned
	DoctorAsStranger                    = store.DoctorAsStranger
	DoctorCheckpoint                    = store.DoctorCheckpoint
	DoctorControllerBinding             = store.DoctorControllerBinding
	DoctorIdentifiedView                = store.DoctorIdentifiedView
	DoctorNotChecked                    = store.DoctorNotChecked
	DoctorPolicyCommitment              = store.DoctorPolicyCommitment
	DoctorProbeCheckpoints              = store.DoctorProbeCheckpoints
	DoctorProbeHistoryCard              = store.DoctorProbeHistoryCard
	DoctorProbeStandardCard             = store.DoctorProbeStandardCard
	DoctorSelfAttested                  = store.DoctorSelfAttested
	DoctorSettingPrefix                 = store.DoctorSettingPrefix
	DoctorSharing                       = store.DoctorSharing
	DoctorStateAnswered                 = store.DoctorStateAnswered
	DoctorStateMatch                    = store.DoctorStateMatch
	DoctorStateMismatch                 = store.DoctorStateMismatch
	DoctorStateMissing                  = store.DoctorStateMissing
	DoctorStateNone                     = store.DoctorStateNone
	DoctorStateNotChecked               = store.DoctorStateNotChecked
	DoctorStateOff                      = store.DoctorStateOff
	DoctorStateOn                       = store.DoctorStateOn
	DoctorStatePresent                  = store.DoctorStatePresent
	DoctorStateSelfAttested             = store.DoctorStateSelfAttested
	DoctorStateUnbound                  = store.DoctorStateUnbound
	DoctorStateUnsupported              = store.DoctorStateUnsupported
	DoctorStateUnwitnessed              = store.DoctorStateUnwitnessed
	DoctorStateWitnessed                = store.DoctorStateWitnessed
	DoctorStrangerView                  = store.DoctorStrangerView
	DoctorUnsupported                   = store.DoctorUnsupported
	DoctorWitnessed                     = store.DoctorWitnessed
	EntryKindFormatSwitch               = store.EntryKindFormatSwitch
	EntryKindStamp                      = store.EntryKindStamp
	EvidenceCheckpoint                  = store.EvidenceCheckpoint
	EvidenceCheckpointRecords           = store.EvidenceCheckpointRecords
	EvidenceFork                        = store.EvidenceFork
	ExtensionContractReport             = store.ExtensionContractReport
	ExtensionInclusion                  = store.ExtensionInclusion
	ExtensionPayloads                   = store.ExtensionPayloads
	ExtensionSubject                    = store.ExtensionSubject
	FactKindBook                        = store.FactKindBook
	FactKindJournal                     = store.FactKindJournal
	FieldAskedLogDays                   = store.FieldAskedLogDays
	FieldMoreThanStd                    = store.FieldMoreThanStd
	FieldReceipt                        = store.FieldReceipt
	FieldStandardHistory                = store.FieldStandardHistory
	FieldStaple                         = store.FieldStaple
	FieldUnderContract                  = store.FieldUnderContract
	FieldUnsignedAsks                   = store.FieldUnsignedAsks
	FieldWindow                         = store.FieldWindow
	FindingPolicyMismatch               = store.FindingPolicyMismatch
	HalfMemberAmountCommitment          = store.HalfMemberAmountCommitment
	HalfMemberBookID                    = store.HalfMemberBookID
	HalfMemberCommitAlg                 = store.HalfMemberCommitAlg
	HalfMemberCurrencyCommitment        = store.HalfMemberCurrencyCommitment
	HalfMemberDealID                    = store.HalfMemberDealID
	HalfMemberRecordedAt                = store.HalfMemberRecordedAt
	HeaderMember                        = store.HeaderMember
	HeaderVersion                       = store.HeaderVersion
	HeldBundleReliedByClose             = store.HeldBundleReliedByClose
	HolderNode                          = store.HolderNode
	HolderPerson                        = store.HolderPerson
	HostChainKind                       = store.HostChainKind
	HostDepth                           = store.HostDepth
	HostMaxMembers                      = store.HostMaxMembers
	HumanReport                         = store.HumanReport
	InclusionKindSCITTReceiptUnverified = store.InclusionKindSCITTReceiptUnverified
	Insufficient                        = store.Insufficient
	JoinExchangeID                      = store.JoinExchangeID
	JoinRequestDigest                   = store.JoinRequestDigest
	JournalLogID                        = store.JournalLogID
	KindCLLCheckpoint                   = store.KindCLLCheckpoint
	KindCLLConsistencyProof             = store.KindCLLConsistencyProof
	KindCLLInclusionProof               = store.KindCLLInclusionProof
	LegacyDefaultPolicyName             = store.LegacyDefaultPolicyName
	LegalHold                           = store.LegalHold
	MCPProtocolVersion                  = store.MCPProtocolVersion
	MCPToolManifest                     = store.MCPToolManifest
	MCPToolRecordPush                   = store.MCPToolRecordPush
	MCPToolRequest                      = store.MCPToolRequest
	Matched                             = store.Matched
	MaxBundleBytes                      = store.MaxBundleBytes
	MaxBundleValues                     = store.MaxBundleValues
	MaxHistoryWindow                    = store.MaxHistoryWindow
	MaxReplyBytes                       = store.MaxReplyBytes
	MaxReplyDepth                       = store.MaxReplyDepth
	MaxReplyItems                       = store.MaxReplyItems
	MaxReplyReceipts                    = store.MaxReplyReceipts
	MediaTypeCBOR                       = store.MediaTypeCBOR
	MediaTypeJSON                       = store.MediaTypeJSON
	MembershipExchangeID                = store.MembershipExchangeID
	MembershipFieldPrefix               = store.MembershipFieldPrefix
	MembershipLog                       = store.MembershipLog
	MinHistoryWindow                    = store.MinHistoryWindow
	MinimumAbsenceWindow                = store.MinimumAbsenceWindow
	NoOmissionFound                     = store.NoOmissionFound
	ObligationReference                 = store.ObligationReference
	ObservedEvent                       = store.ObservedEvent
	OmissionsFound                      = store.OmissionsFound
	OutcomeArtifact                     = store.OutcomeArtifact
	OutcomeArtifactFailed               = store.OutcomeArtifactFailed
	OutcomeRefusal                      = store.OutcomeRefusal
	OutcomeRefusalNonconforming         = store.OutcomeRefusalNonconforming
	PackBaseline                        = store.PackBaseline
	PackProfile                         = store.PackProfile
	Partial                             = store.Partial
	PayloadsAll                         = store.PayloadsAll
	PayloadsSelected                    = store.PayloadsSelected
	PlacementClockStated                = store.PlacementClockStated
	PlacementRungSelfAttested           = store.PlacementRungSelfAttested
	PolicyChangeProfile                 = store.PolicyChangeProfile
	PolicyMatch                         = store.PolicyMatch
	PolicyMismatch                      = store.PolicyMismatch
	PolicyNotChecked                    = store.PolicyNotChecked
	PolicyProfile                       = store.PolicyProfile
	ProducerClaim                       = store.ProducerClaim
	ProfileID                           = store.ProfileID
	ProfileIDv1                         = store.ProfileIDv1
	ProfileNone                         = store.ProfileNone
	ReasonCoverageUnsatisfiable         = store.ReasonCoverageUnsatisfiable
	ReasonDeadlineUnmet                 = store.ReasonDeadlineUnmet
	ReasonDerivationUnsupported         = store.ReasonDerivationUnsupported
	ReasonNoSuchSubject                 = store.ReasonNoSuchSubject
	ReasonNotAuthorized                 = store.ReasonNotAuthorized
	ReasonPolicyDeclined                = store.ReasonPolicyDeclined
	ReasonRequestMalformed              = store.ReasonRequestMalformed
	ReasonRetentionExpired              = store.ReasonRetentionExpired
	Rebuts                              = store.Rebuts
	RecordHeaderMember                  = store.RecordHeaderMember
	RecordTypeAbsence                   = store.RecordTypeAbsence
	RecordTypeAcknowledgement           = store.RecordTypeAcknowledgement
	RecordTypeBookClose                 = store.RecordTypeBookClose
	RecordTypeClose                     = store.RecordTypeClose
	RecordTypeDisclosure                = store.RecordTypeDisclosure
	RecordTypeEvidenceResult            = store.RecordTypeEvidenceResult
	RecordTypeHeldBundle                = store.RecordTypeHeldBundle
	RecordTypeIndexRoot                 = store.RecordTypeIndexRoot
	RecordTypeLifecycle                 = store.RecordTypeLifecycle
	RecordTypePolicy                    = store.RecordTypePolicy
	RecordTypeRebuttal                  = store.RecordTypeRebuttal
	RecordTypeRequest                   = store.RecordTypeRequest
	RecordTypeRequestAnswered           = store.RecordTypeRequestAnswered
	RecordTypeResponse                  = store.RecordTypeResponse
	RecordTypeRetentionCommitment       = store.RecordTypeRetentionCommitment
	RecordTypeSubjectClose              = store.RecordTypeSubjectClose
	RecordTypeSubjectRoot               = store.RecordTypeSubjectRoot
	RecordTypeUnavailableWindow         = store.RecordTypeUnavailableWindow
	RecordTypeWindowChain               = store.RecordTypeWindowChain
	RecordTypeWindowClose               = store.RecordTypeWindowClose
	RecordTypeWindowOpen                = store.RecordTypeWindowOpen
	RecordTypeWindowPlace               = store.RecordTypeWindowPlace
	RefusalPolicySpecific               = store.RefusalPolicySpecific
	RefusalPolicyUniform                = store.RefusalPolicyUniform
	RelationshipCounterparty            = store.RelationshipCounterparty
	RelationshipIdentified              = store.RelationshipIdentified
	RelationshipStranger                = store.RelationshipStranger
	ReportLimit                         = store.ReportLimit
	ReproductionClockCaller             = store.ReproductionClockCaller
	RequestDraft                        = store.RequestDraft
	RequestDraft01                      = store.RequestDraft01
	RequestDraft02                      = store.RequestDraft02
	RequestDraft03                      = store.RequestDraft03
	Resolves                            = store.Resolves
	SemanticJudgment                    = store.SemanticJudgment
	SetComplete                         = store.SetComplete
	SetNotShown                         = store.SetNotShown
	SetUndecided                        = store.SetUndecided
	ShelfFactsFormat                    = store.ShelfFactsFormat
	ShelfVersion                        = store.ShelfVersion
	ShelfVersionFacts                   = store.ShelfVersionFacts
	ShelfVersionWindow                  = store.ShelfVersionWindow
	ShelfVersionWindowGrace             = store.ShelfVersionWindowGrace
	ShelfVersionWindowJournal           = store.ShelfVersionWindowJournal
	ShelfVersionWindowPredecessor       = store.ShelfVersionWindowPredecessor
	SubjectBundleFull                   = store.SubjectBundleFull
	SubjectBundleProjection             = store.SubjectBundleProjection
	SubjectCheckpointRange              = store.SubjectCheckpointRange
	SubjectCheckpoints                  = store.SubjectCheckpoints
	SubjectCorrelation                  = store.SubjectCorrelation
	SubjectExchange                     = store.SubjectExchange
	SubjectFullHistory                  = store.SubjectFullHistory
	SubjectIDIndexName                  = store.SubjectIDIndexName
	SubjectLevelHolderAssertion         = store.SubjectLevelHolderAssertion
	SubjectLevelHolderCommitment        = store.SubjectLevelHolderCommitment
	SubjectLevelLogPrefix               = store.SubjectLevelLogPrefix
	SubjectRange                        = store.SubjectRange
	SubjectRecord                       = store.SubjectRecord
	SubstrateKindCLL                    = store.SubstrateKindCLL
	SubstrateKindSCITTReceipt           = store.SubstrateKindSCITTReceipt
	Supersedes                          = store.Supersedes
	SystemOfRecordFact                  = store.SystemOfRecordFact
	TimeMarkerMember                    = store.TimeMarkerMember
	UnavailableWindowText               = store.UnavailableWindowText
	Undecided                           = store.Undecided
	Unilateral                          = store.Unilateral
	UnprovenInputsTitle                 = store.UnprovenInputsTitle
	Unresolved                          = store.Unresolved
	Unwitnessed                         = store.Unwitnessed
	WindowChainRecordVersion            = store.WindowChainRecordVersion
	WindowChainVersion                  = store.WindowChainVersion
	WindowChainVersionPredecessor       = store.WindowChainVersionPredecessor
	WindowCloseVersion                  = store.WindowCloseVersion
	WindowCloseVersionV2                = store.WindowCloseVersionV2
	WindowDay                           = store.WindowDay
	WindowMonth                         = store.WindowMonth
	WindowOpenVersion                   = store.WindowOpenVersion
	WindowPlaceVersion                  = store.WindowPlaceVersion
	WindowQuarter                       = store.WindowQuarter
	WindowWeek                          = store.WindowWeek
	WindowYear                          = store.WindowYear
	Withheld                            = store.Withheld
	WitnessInvalid                      = store.WitnessInvalid
	WitnessNotChecked                   = store.WitnessNotChecked
	WitnessReceiptsMember               = store.WitnessReceiptsMember
	WitnessVerified                     = store.WitnessVerified
	Witnessed                           = store.Witnessed
)

// Variables (the same values, so errors.Is holds) of store.
var (
	ErrBookClosed       = store.ErrBookClosed
	ErrBusy             = store.ErrBusy
	ErrClockBehind      = store.ErrClockBehind
	ErrCorrupt          = store.ErrCorrupt
	ErrDeleted          = store.ErrDeleted
	ErrHeldCited        = store.ErrHeldCited
	ErrInGrace          = store.ErrInGrace
	ErrInvalid          = store.ErrInvalid
	ErrLegalHold        = store.ErrLegalHold
	ErrMaterialWithheld = store.ErrMaterialWithheld
	ErrNeverList        = store.ErrNeverList
	ErrNoPolicy         = store.ErrNoPolicy
	ErrNotCovered       = store.ErrNotCovered
	ErrNotFound         = store.ErrNotFound
	ErrOverLimit        = store.ErrOverLimit
	ErrRefused          = store.ErrRefused
	ErrReleased         = store.ErrReleased
	ErrStaleRound       = store.ErrStaleRound
	ErrUnavailable      = store.ErrUnavailable
	ErrUnsupported      = store.ErrUnsupported
	ErrWindowClosed     = store.ErrWindowClosed
	NeverList           = store.NeverList
	RefusalReasons      = store.RefusalReasons
	SettingsFields      = store.SettingsFields
	SubjectForms        = store.SubjectForms
)

// AttachCardReceipt is store.AttachCardReceipt.
func AttachCardReceipt(card []byte, holder string, anchor string, statement []byte, receipt []byte, policy witness.AnchorWitnessPolicy) ([]byte, error) {
	return store.AttachCardReceipt(card, holder, anchor, statement, receipt, policy)
}

// BuildCardStatement is store.BuildCardStatement.
func BuildCardStatement(ctx context.Context, signer store.Signer, card []byte, anchor string) ([]byte, error) {
	return store.BuildCardStatement(ctx, signer, card, anchor)
}

// ChainPredecessorFromBook is store.ChainPredecessorFromBook.
func ChainPredecessorFromBook(ctx context.Context, book *store.Book, receipts func(context.Context, store.Checkpoint) ([]json.RawMessage, error)) (*store.ChainPredecessor, error) {
	return store.ChainPredecessorFromBook(ctx, book, receipts)
}

// CheckCardRegistered is store.CheckCardRegistered.
func CheckCardRegistered(card []byte, env store.Envelope, statements [][]byte, policy witness.AnchorWitnessPolicy) store.CardRegisteredReport {
	return store.CheckCardRegistered(card, env, statements, policy)
}

// CheckHistoryCard2 is store.CheckHistoryCard2.
func CheckHistoryCard2(artifact []byte, anchor string) error {
	return store.CheckHistoryCard2(artifact, anchor)
}

// CheckStandardHistoryMaterial is store.CheckStandardHistoryMaterial.
func CheckStandardHistoryMaterial(m store.StandardHistoryMaterial) (store.StandardHistoryCheck, error) {
	return store.CheckStandardHistoryMaterial(m)
}

// CheckStaple is store.CheckStaple.
func CheckStaple(s store.Staple, holder string) (store.StapleCheck, error) {
	return store.CheckStaple(s, holder)
}

// DefaultDisclosurePolicy is store.DefaultDisclosurePolicy.
func DefaultDisclosurePolicy(holder string) (store.DisclosurePolicy, error) {
	return store.DefaultDisclosurePolicy(holder)
}

// DefaultSharePolicy is store.DefaultSharePolicy.
func DefaultSharePolicy() store.SharePolicy {
	return store.DefaultSharePolicy()
}

// DeriveStandardHistory is store.DeriveStandardHistory.
func DeriveStandardHistory(holderKind string, asOf standardhistory.AsOf, policy standardhistory.Policy, deals []standardhistory.Deal) ([]byte, error) {
	return store.DeriveStandardHistory(holderKind, asOf, policy, deals)
}

// DerivedFillers is store.DerivedFillers.
func DerivedFillers(seed []byte, count uint64, used map[uint64]bool) (map[uint64][]byte, error) {
	return store.DerivedFillers(seed, count, used)
}

// DiffBundles is store.DiffBundles.
func DiffBundles(higher []byte, lower []byte) (store.BundleDiff, error) {
	return store.DiffBundles(higher, lower)
}

// DisclosurePolicyFromPack is store.DisclosurePolicyFromPack.
func DisclosurePolicyFromPack(m store.DisclosurePack) (store.DisclosurePolicy, error) {
	return store.DisclosurePolicyFromPack(m)
}

// EncodeRequest is store.EncodeRequest.
func EncodeRequest(r store.EvidenceRequest, mediaType string) ([]byte, error) {
	return store.EncodeRequest(r, mediaType)
}

// EntryID is store.EntryID.
func EntryID(doc any) ([32]byte, []byte, error) {
	return store.EntryID(doc)
}

// EpistemicTypes is store.EpistemicTypes.
func EpistemicTypes() []store.EpistemicType {
	return store.EpistemicTypes()
}

// ForeignBundle is store.ForeignBundle.
func ForeignBundle(ctx context.Context, checkpoint []byte, records []store.ForeignRecord, root string) ([]byte, error) {
	return store.ForeignBundle(ctx, checkpoint, records, root)
}

// ForeignBundleWithKeys is store.ForeignBundleWithKeys.
func ForeignBundleWithKeys(ctx context.Context, checkpoint []byte, records []store.ForeignRecord, root string, candidateKeys []cosekey.Key) ([]byte, error) {
	return store.ForeignBundleWithKeys(ctx, checkpoint, records, root, candidateKeys)
}

// KeyID is store.KeyID.
func KeyID(s store.Signer) string {
	return store.KeyID(s)
}

// LinkTypes is store.LinkTypes.
func LinkTypes() []store.LinkType {
	return store.LinkTypes()
}

// MigratePayloadDir is store.MigratePayloadDir.
func MigratePayloadDir(ctx context.Context, p1 store.Store, originals store.ArtifactStore, dir string) (int, error) {
	return store.MigratePayloadDir(ctx, p1, originals, dir)
}

// NewEd25519Signer is store.NewEd25519Signer.
func NewEd25519Signer(private ed25519.PrivateKey) (*store.Ed25519Signer, error) {
	return store.NewEd25519Signer(private)
}

// NewOpening is store.NewOpening.
func NewOpening(text string) (store.Opening, error) {
	return store.NewOpening(text)
}

// NewRecordIDIndex is store.NewRecordIDIndex.
func NewRecordIDIndex() *store.SortedMerkleIndex {
	return store.NewRecordIDIndex()
}

// NewSCITTReceiptSubstrate is store.NewSCITTReceiptSubstrate.
func NewSCITTReceiptSubstrate(serviceID string, registrar store.Registrar) (*store.SCITTReceiptSubstrate, error) {
	return store.NewSCITTReceiptSubstrate(serviceID, registrar)
}

// NewSubjectIDIndex is store.NewSubjectIDIndex.
func NewSubjectIDIndex() *store.SortedMerkleIndex {
	return store.NewSubjectIDIndex()
}

// NewSubjectIndex is store.NewSubjectIndex.
func NewSubjectIndex() *store.SortedMerkleIndex {
	return store.NewSubjectIndex()
}

// NewTokenIndex is store.NewTokenIndex.
func NewTokenIndex() *store.TokenIndex {
	return store.NewTokenIndex()
}

// NewWindowLimiter is store.NewWindowLimiter.
func NewWindowLimiter(n int, window time.Duration) *store.WindowLimiter {
	return store.NewWindowLimiter(n, window)
}

// Open is store.Open.
func Open(ctx context.Context, cfg store.Config) (*store.Book, error) {
	return store.Open(ctx, cfg)
}

// OpenCLL is store.OpenCLL.
func OpenCLL(path string, logID string, checkpointKey ed25519.PrivateKey) (*store.CLLSubstrate, error) {
	return store.OpenCLL(path, logID, checkpointKey)
}

// OpenCLLSQLite is store.OpenCLLSQLite.
func OpenCLLSQLite(path string, logID string, checkpointKey ed25519.PrivateKey) (*store.CLLSubstrate, error) {
	return store.OpenCLLSQLite(path, logID, checkpointKey)
}

// OpenFileStore is store.OpenFileStore.
func OpenFileStore(dir string) (*store.FileStore, error) {
	return store.OpenFileStore(dir)
}

// OpenHalf is store.OpenHalf.
func OpenHalf(h store.Half, openings map[string]store.Opening) store.Half {
	return store.OpenHalf(h, openings)
}

// OpenOriginalsFile is store.OpenOriginalsFile.
func OpenOriginalsFile(ctx context.Context, path string, namespace string, trusted ...ed25519.PublicKey) (store.ArtifactStore, error) {
	return store.OpenOriginalsFile(ctx, path, namespace, trusted...)
}

// OpenOriginalsFileWithOptions is store.OpenOriginalsFileWithOptions.
func OpenOriginalsFileWithOptions(ctx context.Context, path string, namespace string, trusted []ed25519.PublicKey, opts ...artifact.Option) (store.ArtifactStore, error) {
	return store.OpenOriginalsFileWithOptions(ctx, path, namespace, trusted, opts...)
}

// OpenSQLiteIndex is store.OpenSQLiteIndex.
func OpenSQLiteIndex(path string) (*store.SQLiteIndex, error) {
	return store.OpenSQLiteIndex(path)
}

// OpenSQLiteShelf is store.OpenSQLiteShelf.
func OpenSQLiteShelf(ctx context.Context, cfg store.ShelfConfig) (*store.Shelf, error) {
	return store.OpenSQLiteShelf(ctx, cfg)
}

// OpenStampHost is store.OpenStampHost.
func OpenStampHost(ctx context.Context, cfg store.StampHostConfig) (*store.StampHost, error) {
	return store.OpenStampHost(ctx, cfg)
}

// OpenedFieldsAgree is store.OpenedFieldsAgree.
func OpenedFieldsAgree(required ...string) store.ContentCheck {
	return store.OpenedFieldsAgree(required...)
}

// OpeningsFor is store.OpeningsFor.
func OpeningsFor(kind string, audience store.Audience) (bool, bool, error) {
	return store.OpeningsFor(kind, audience)
}

// ParseDisclosurePack is store.ParseDisclosurePack.
func ParseDisclosurePack(member []byte) (store.DisclosurePack, error) {
	return store.ParseDisclosurePack(member)
}

// ParsePolicyChange is store.ParsePolicyChange.
func ParsePolicyChange(data []byte) (store.PolicyChange, error) {
	return store.ParsePolicyChange(data)
}

// ParseReply is store.ParseReply.
func ParseReply(m store.Message) (store.Reply, error) {
	return store.ParseReply(m)
}

// ParseWitnessDirectory is store.ParseWitnessDirectory.
func ParseWitnessDirectory(raw []byte) ([]store.WitnessRow, error) {
	return store.ParseWitnessDirectory(raw)
}

// PolicyCheck is store.PolicyCheck.
func PolicyCheck(in store.PolicyCheckInput) store.PolicyCheckResult {
	return store.PolicyCheck(in)
}

// PushA2AExtension is store.PushA2AExtension.
func PushA2AExtension() []byte {
	return store.PushA2AExtension()
}

// ReadClose is store.ReadClose.
func ReadClose(h store.Header) (*store.CloseStatement, *store.LegacyCloseStatement, error) {
	return store.ReadClose(h)
}

// ReadEarlierPolicy is store.ReadEarlierPolicy.
func ReadEarlierPolicy(member []byte, defs store.EarlierDefinitions) (store.EarlierReading, error) {
	return store.ReadEarlierPolicy(member, defs)
}

// ReadShelfWindow is store.ReadShelfWindow.
func ReadShelfWindow(ctx context.Context, path string) (*store.WindowPolicy, error) {
	return store.ReadShelfWindow(ctx, path)
}

// ReadShelfWindowFrom is store.ReadShelfWindowFrom.
func ReadShelfWindowFrom(ctx context.Context, db *sql.DB) (*store.WindowPolicy, error) {
	return store.ReadShelfWindowFrom(ctx, db)
}

// ReadTimeMarker is store.ReadTimeMarker.
func ReadTimeMarker(capsule []byte) (store.TimeMarker, error) {
	return store.ReadTimeMarker(capsule)
}

// RecomputeDealReconcile is store.RecomputeDealReconcile.
func RecomputeDealReconcile(in store.DealReconcileInput) (store.DealReconcile, error) {
	return store.RecomputeDealReconcile(in)
}

// ReconcileAsked is store.ReconcileAsked.
func ReconcileAsked(asked []store.AskedExchange) store.AskedReport {
	return store.ReconcileAsked(asked)
}

// ReconcileHalves is store.ReconcileHalves.
func ReconcileHalves(a store.HalfSet, b store.HalfSet, compare store.Comparator) ([]store.PairResult, store.Tallies) {
	return store.ReconcileHalves(a, b, compare)
}

// ReconcileHalvesWith is store.ReconcileHalvesWith.
func ReconcileHalvesWith(a store.HalfSet, b store.HalfSet, check store.ContentCheck) ([]store.PairResult, store.Tallies) {
	return store.ReconcileHalvesWith(a, b, check)
}

// RegisterCard is store.RegisterCard.
func RegisterCard(ctx context.Context, signer store.Signer, card []byte, env store.Envelope, registrar store.CardStatementRegistrar, policy witness.AnchorWitnessPolicy) ([]byte, error) {
	return store.RegisterCard(ctx, signer, card, env, registrar, policy)
}

// SamePayloadCommitments is store.SamePayloadCommitments.
func SamePayloadCommitments(a store.Half, b store.Half) bool {
	return store.SamePayloadCommitments(a, b)
}

// StampProofRecomputes is store.StampProofRecomputes.
func StampProofRecomputes(v store.VerifiedStampProof, recordIDs []string) (bool, error) {
	return store.StampProofRecomputes(v, recordIDs)
}

// StatusOfClose is store.StatusOfClose.
func StatusOfClose(closeID string, counterpartyBookID string, counterpartyCheckpointKey string, counterparty store.VerifiedBundle) (store.CloseStatus, error) {
	return store.StatusOfClose(closeID, counterpartyBookID, counterpartyCheckpointKey, counterparty)
}

// SubjectBundleDefinition is store.SubjectBundleDefinition.
func SubjectBundleDefinition(form string, recipients []string, fields []string) (store.DerivationDefinition, error) {
	return store.SubjectBundleDefinition(form, recipients, fields)
}

// SubjectsOfRecord is store.SubjectsOfRecord.
func SubjectsOfRecord(records []store.PeerRecord, id string) []string {
	return store.SubjectsOfRecord(records, id)
}

// SuccessorSince is store.SuccessorSince.
func SuccessorSince(committedAt time.Time) time.Time {
	return store.SuccessorSince(committedAt)
}

// SyncedFile is store.SyncedFile.
func SyncedFile(p0 store.ArtifactStore, path string) store.ArtifactStore {
	return store.SyncedFile(p0, path)
}

// VerifyBookEvidence is store.VerifyBookEvidence.
func VerifyBookEvidence(e store.BookEvidence, checkpointKey string, shelfLogID string, witnesses witness.Directory) (store.HandoverTimes, error) {
	return store.VerifyBookEvidence(e, checkpointKey, shelfLogID, witnesses)
}

// VerifyBundle is store.VerifyBundle.
func VerifyBundle(data []byte) (store.VerifiedBundle, error) {
	return store.VerifyBundle(data)
}

// VerifyBundleAnswer is store.VerifyBundleAnswer.
func VerifyBundleAnswer(data []byte, keys store.ResponderKeys) (store.VerifiedBundle, error) {
	return store.VerifyBundleAnswer(data, keys)
}

// VerifyCheckpoints is store.VerifyCheckpoints.
func VerifyCheckpoints(checkpoints []store.Checkpoint, consistency []store.ConsistencyEvidence, pinnedKey string) (store.Checkpoint, error) {
	return store.VerifyCheckpoints(checkpoints, consistency, pinnedKey)
}

// VerifyHandover is store.VerifyHandover.
func VerifyHandover(h store.Handover, pinnedKey string, witnesses witness.Directory) (store.HandoverResult, error) {
	return store.VerifyHandover(h, pinnedKey, witnesses)
}

// VerifyHandoverTimes is store.VerifyHandoverTimes.
func VerifyHandoverTimes(h store.Handover, pinnedKey string, witnesses witness.Directory) (store.HandoverTimes, error) {
	return store.VerifyHandoverTimes(h, pinnedKey, witnesses)
}

// VerifyKeyRange is store.VerifyKeyRange.
func VerifyKeyRange(root store.IndexRoot, lo string, hi string, proof store.KeyRangeProof) ([]string, error) {
	return store.VerifyKeyRange(root, lo, hi, proof)
}

// VerifyLeaf is store.VerifyLeaf.
func VerifyLeaf(root store.IndexRoot, proof store.LeafProof) error {
	return store.VerifyLeaf(root, proof)
}

// VerifyOpening is store.VerifyOpening.
func VerifyOpening(commitment string, o store.Opening) bool {
	return store.VerifyOpening(commitment, o)
}

// VerifyOpenings is store.VerifyOpenings.
func VerifyOpenings(fact store.BookFact, link *store.FactOpening, status *store.FactOpening) error {
	return store.VerifyOpenings(fact, link, status)
}

// VerifyReportCoverage is store.VerifyReportCoverage.
func VerifyReportCoverage(bundle []byte, opts store.CoverageOptions) (store.ReportCoverage, error) {
	return store.VerifyReportCoverage(bundle, opts)
}

// VerifyStampProof is store.VerifyStampProof.
func VerifyStampProof(p store.StampProof) (store.VerifiedStampProof, error) {
	return store.VerifyStampProof(p)
}

// VerifySubjectBundle is store.VerifySubjectBundle.
func VerifySubjectBundle(data []byte) (store.VerifiedSubject, error) {
	return store.VerifySubjectBundle(data)
}

// VerifyWindowChain is store.VerifyWindowChain.
func VerifyWindowChain(chain store.WindowChain, opts store.VerifyChainOptions) ([]store.VerifiedWindow, []store.ChainFinding) {
	return store.VerifyWindowChain(chain, opts)
}

// VerifyWitnessReceipt is store.VerifyWitnessReceipt.
func VerifyWitnessReceipt(statement []byte, receipt store.WitnessReceipt, directory witness.Directory) (store.WitnessCheck, string, error) {
	return store.VerifyWitnessReceipt(statement, receipt, directory)
}

// VerifyWitnessReceiptTime is store.VerifyWitnessReceiptTime.
func VerifyWitnessReceiptTime(statement []byte, receipt store.WitnessReceipt, directory witness.Directory) (store.WitnessCheck, string, time.Time, bool, error) {
	return store.VerifyWitnessReceiptTime(statement, receipt, directory)
}
