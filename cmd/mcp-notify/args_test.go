package main

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The container image runs `mcp-notify --config /app/config.yaml`, and the docs
// show the same, so the flag has to reach the config loader.
func TestParseArgsReadsTheConfigPath(t *testing.T) {
	for _, args := range [][]string{
		{"--config", "/app/config.yaml"},
		{"-config", "/app/config.yaml"},
		{"--config=/app/config.yaml"},
	} {
		path, err := parseArgs(args, &bytes.Buffer{})
		require.NoError(t, err, args)
		assert.Equal(t, "/app/config.yaml", path, args)
	}
}

func TestParseArgsWithoutFlagsSearchesTheDefaultLocations(t *testing.T) {
	path, err := parseArgs(nil, &bytes.Buffer{})
	require.NoError(t, err)
	assert.Empty(t, path)
}

func TestParseArgsRefusesWhatItDoesNotUnderstand(t *testing.T) {
	var out bytes.Buffer
	_, err := parseArgs([]string{"--confg", "x.yaml"}, &out)
	require.Error(t, err)
	assert.Contains(t, out.String(), "-config", "usage lists the flag")

	_, err = parseArgs([]string{"serve"}, &bytes.Buffer{})
	require.Error(t, err, "a stray argument is an error, not silently ignored")
}
