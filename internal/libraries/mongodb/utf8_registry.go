package mongodb

import (
	"fmt"
	"reflect"
	"strings"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/bsoncodec"
	"go.mongodb.org/mongo-driver/bson/bsonrw"
)

var stringType = reflect.TypeOf("")

// BuildUTF8SafeRegistry returns a BSON registry that sanitizes all string values
// before encoding to avoid invalid UTF-8 errors in BSON serialization.
func BuildUTF8SafeRegistry() *bsoncodec.Registry {
	registry := bson.NewRegistry()
	registry.RegisterTypeEncoder(stringType, bsoncodec.ValueEncoderFunc(encodeUTF8SafeString))
	return registry
}

func encodeUTF8SafeString(_ bsoncodec.EncodeContext, vw bsonrw.ValueWriter, val reflect.Value) error {
	if !val.IsValid() || val.Type() != stringType {
		return bsoncodec.ValueEncoderError{
			Name:     "UTF8SafeStringEncoder",
			Types:    []reflect.Type{stringType},
			Received: val,
		}
	}

	raw := val.String()
	if !utf8.ValidString(raw) {
		raw = strings.ToValidUTF8(raw, "")
	}

	if err := vw.WriteString(raw); err != nil {
		return fmt.Errorf("failed to write UTF-8 safe string: %w", err)
	}
	return nil
}
