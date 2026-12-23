package styles

import (
	"testing"

	"gotest.tools/v3/assert"
)

func TestCommandDescriptionsAreAsReadableAsFlagDescriptions(t *testing.T) {
	scheme := FrappeColorScheme(nil)

	assert.Equal(t, scheme.Base, scheme.Description)
}
