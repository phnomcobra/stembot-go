package processor

import (
	"fmt"

	"github.com/grahms/godantic"
)

// Shadow structs describing only the required fields of select ControlForm
// variants, used to validate incoming /control requests with godantic before
// dispatching them. Wire (de)serialization itself is handled separately by
// models.UnmarshalControlForm, since godantic validates required-field
// presence but does not support discriminated-union decoding.
type requiredCreatePeer struct {
	Agtuuid *string `json:"agtuuid" binding:"required"`
}
type requiredDiscoverPeer struct {
	URL *string `json:"url" binding:"required"`
}
type requiredCheckTicket struct {
	Tckuuid *string `json:"tckuuid" binding:"required"`
}
type requiredCloseTicket struct {
	Tckuuid *string `json:"tckuuid" binding:"required"`
}
type requiredCreateUserKey struct {
	Objuuid *string `json:"objuuid" binding:"required"`
}
type requiredLoadFile struct {
	Path *string `json:"path" binding:"required"`
}
type requiredWriteFile struct {
	B64zlib *string `json:"b64zlib" binding:"required"`
	Path    *string `json:"path" binding:"required"`
}

// validateControlFormFields checks that raw (the top-level JSON payload of a
// ControlForm whose "type" field equals kind) has its required fields
// present, returning a descriptive error if not. Variants with no required
// fields beyond "type" (e.g. get_peers, get_config) are not checked.
func validateControlFormFields(kind string, raw []byte) error {
	v := godantic.Validate{AllowUnknownFields: true}
	switch kind {
	case "create_peer":
		var s requiredCreatePeer
		return wrapValidationErr(v.BindJSON(raw, &s))
	case "discover_peer":
		var s requiredDiscoverPeer
		return wrapValidationErr(v.BindJSON(raw, &s))
	case "check_ticket":
		var s requiredCheckTicket
		return wrapValidationErr(v.BindJSON(raw, &s))
	case "close_ticket":
		var s requiredCloseTicket
		return wrapValidationErr(v.BindJSON(raw, &s))
	case "create_user_key":
		var s requiredCreateUserKey
		return wrapValidationErr(v.BindJSON(raw, &s))
	case "load_file":
		var s requiredLoadFile
		return wrapValidationErr(v.BindJSON(raw, &s))
	case "write_file":
		var s requiredWriteFile
		return wrapValidationErr(v.BindJSON(raw, &s))
	default:
		return nil
	}
}

func wrapValidationErr(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("control form validation failed: %w", err)
}
