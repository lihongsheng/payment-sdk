// Package params preserves the SDK's original schema types and constants.
package params

import (
	form "github.com/lihongsheng/payment-sdk/schema-form"
)

type InputType = form.InputType
type ValidateType = form.ValidateType
type SchemaType = form.SchemaType
type Schema = form.Schema
type SchemaEnum = form.SchemaEnum
type UISchema = form.UISchema

const (
	InputSelect        = form.InputSelect
	InputRadio         = form.InputRadio
	InputCheckbox      = form.InputCheckbox
	InputText          = form.InputText
	InputNumber        = form.InputNumber
	InputPassword      = form.InputPassword
	InputTextarea      = form.InputTextarea
	InputSwitch        = form.InputSwitch
	ValidateString     = form.ValidateString
	ValidateInt        = form.ValidateInt
	ValidateEmail      = form.ValidateEmail
	ValidatePhone      = form.ValidatePhone
	ValidateDomain     = form.ValidateDomain
	ValidateUrl        = form.ValidateUrl
	ValidateReg        = form.ValidateReg
	ValidateRsaPublic  = form.ValidateRsaPublic
	ValidateRsaPrivate = form.ValidateRsaPrivate
	ValidateRsaCert    = form.ValidateRsaCert
	SchemaString       = form.SchemaString
	SchemaInteger      = form.SchemaInteger
	SchemaNumber       = form.SchemaNumber
	SchemaBoolean      = form.SchemaBoolean
	SchemaArray        = form.SchemaArray
	SchemaObject       = form.SchemaObject
)
