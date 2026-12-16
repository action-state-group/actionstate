// SPDX-License-Identifier: Apache-2.0

// Package ucp re-exports capsule-evidence's go/store/adapter/ucp,
// where the adapter is maintained.
package ucp

import (
	storeucp "github.com/action-state-group/capsule-evidence/go/store/adapter/ucp"
)

// Types of storeucp.
type (
	Adapter = storeucp.Adapter
)

// Constants of storeucp.
const (
	CheckCheckout             = storeucp.CheckCheckout
	CheckOrder                = storeucp.CheckOrder
	ExtensionMember           = storeucp.ExtensionMember
	KeyBusinessOrigin         = storeucp.KeyBusinessOrigin
	KeyBusinessOriginRejected = storeucp.KeyBusinessOriginRejected
	KeyProfile                = storeucp.KeyProfile
	KeySetName                = storeucp.KeySetName
	ObjectEvidenceLink        = storeucp.ObjectEvidenceLink
	PinKeysOrigin             = storeucp.PinKeysOrigin
	PinKeysRetainedAt         = storeucp.PinKeysRetainedAt
	PinKeysSource             = storeucp.PinKeysSource
	PinOperation              = storeucp.PinOperation
	PinProfileOrigin          = storeucp.PinProfileOrigin
	PropBusinessTrust         = storeucp.PropBusinessTrust
	PropCheckoutSchema        = storeucp.PropCheckoutSchema
	PropELAttribution         = storeucp.PropELAttribution
	PropELCapsuleID           = storeucp.PropELCapsuleID
	PropELChain               = storeucp.PropELChain
	PropELDealCheckout        = storeucp.PropELDealCheckout
	PropELDealMandate         = storeucp.PropELDealMandate
	PropELDealRole            = storeucp.PropELDealRole
	PropELDealTerms           = storeucp.PropELDealTerms
	PropELKeyID               = storeucp.PropELKeyID
	PropELMandateMatch        = storeucp.PropELMandateMatch
	PropELMandateSig          = storeucp.PropELMandateSig
	PropELMember              = storeucp.PropELMember
	PropELProfile             = storeucp.PropELProfile
	PropELRecordDealLink      = storeucp.PropELRecordDealLink
	PropELRecordEntry         = storeucp.PropELRecordEntry
	PropELReference           = storeucp.PropELReference
	PropELResolved            = storeucp.PropELResolved
	PropELSignature           = storeucp.PropELSignature
	PropELTermsDocument       = storeucp.PropELTermsDocument
	PropELTermsOrigin         = storeucp.PropELTermsOrigin
	PropELTermsRole           = storeucp.PropELTermsRole
	PropELTermsStanding       = storeucp.PropELTermsStanding
	PropMAAlg                 = storeucp.PropMAAlg
	PropMAForm                = storeucp.PropMAForm
	PropMAKey                 = storeucp.PropMAKey
	PropMAPresent             = storeucp.PropMAPresent
	PropMASignature           = storeucp.PropMASignature
	PropOrderSchema           = storeucp.PropOrderSchema
	PropResponseSignature     = storeucp.PropResponseSignature
	PropWebhookComponents     = storeucp.PropWebhookComponents
	PropWebhookCoverage       = storeucp.PropWebhookCoverage
	PropWebhookDigest         = storeucp.PropWebhookDigest
	PropWebhookKey            = storeucp.PropWebhookKey
	PropWebhookSignature      = storeucp.PropWebhookSignature
	RecordedCapsules          = storeucp.RecordedCapsules
	RecordedCheckout          = storeucp.RecordedCheckout
	RecordedMandate           = storeucp.RecordedMandate
	RecordedTermsFiles        = storeucp.RecordedTermsFiles
	UCPCommit                 = storeucp.UCPCommit
	UCPVersion                = storeucp.UCPVersion
	Validator                 = storeucp.Validator
)
