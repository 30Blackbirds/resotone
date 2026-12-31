package auth

import (
	"testing"

	"github.com/google/uuid"
)

func TestActorIsAPIKey(t *testing.T) {
	if !(Actor{Sub: APIKeySub(uuid.New())}).IsAPIKey() {
		t.Error("an API key is not known as one")
	}
	if (Actor{Sub: uuid.NewString()}).IsAPIKey() {
		t.Error("a person is taken for an API key")
	}
}
