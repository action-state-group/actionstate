// SPDX-License-Identifier: Apache-2.0

// Package acp re-exports capsule-evidence's go/store/adapter/acp,
// where the adapter is maintained.
package acp

import (
	storeacp "github.com/action-state-group/capsule-evidence/go/store/adapter/acp"
)

// Types of storeacp.
type (
	Adapter = storeacp.Adapter
)

// Constants of storeacp.
const (
	CheckCheckoutSessionSignature  = storeacp.CheckCheckoutSessionSignature
	CheckDelegatePaymentSignature  = storeacp.CheckDelegatePaymentSignature
	CheckOrderEventHMAC            = storeacp.CheckOrderEventHMAC
	CheckOrderSignature            = storeacp.CheckOrderSignature
	MethodDigest                   = storeacp.MethodDigest
	MethodDigestLeg                = storeacp.MethodDigestLeg
	MethodDigestPinned             = storeacp.MethodDigestPinned
	MethodNativeCheckout           = storeacp.MethodNativeCheckout
	MethodNativeOrder              = storeacp.MethodNativeOrder
	MethodNativeOrderWebhook       = storeacp.MethodNativeOrderWebhook
	MethodNativeOrderWebhookAbsent = storeacp.MethodNativeOrderWebhookAbsent
	MethodNativeToken              = storeacp.MethodNativeToken
	MethodObjectForm               = storeacp.MethodObjectForm
	ObjCheckoutSession             = storeacp.ObjCheckoutSession
	ObjDelegatePayment             = storeacp.ObjDelegatePayment
	ObjOrder                       = storeacp.ObjOrder
	PinCarriedDigest               = storeacp.PinCarriedDigest
	PropDigest                     = storeacp.PropDigest
	PropNativeCheck                = storeacp.PropNativeCheck
	PropObjectForm                 = storeacp.PropObjectForm
	SchemaCheckoutPath             = storeacp.SchemaCheckoutPath
	SchemaCheckoutSHA256           = storeacp.SchemaCheckoutSHA256
	SchemaCommit                   = storeacp.SchemaCommit
	SchemaDelegatePaymentPath      = storeacp.SchemaDelegatePaymentPath
	SchemaDelegatePaymentSHA256    = storeacp.SchemaDelegatePaymentSHA256
	WrappedCheckoutSession         = storeacp.WrappedCheckoutSession
	WrappedDelegatePayment         = storeacp.WrappedDelegatePayment
	WrappedOrderEvent              = storeacp.WrappedOrderEvent
)
