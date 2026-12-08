package types

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRegistryServerURLEscapesTheServerName(t *testing.T) {
	assert.Equal(t,
		"https://registry.modelcontextprotocol.io/v0/servers/ac.compare%2Fair-conditioners/versions/latest",
		RegistryServerURL("ac.compare/air-conditioners"))
}
