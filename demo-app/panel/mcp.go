package panel

import (
	"github.com/tungstengo/tungsten/plugins/mcp"

	"app/models"
)

// Assistants lets a user connect an AI assistant that reads the companies
// and the categories they may see. The staff, under Users, stay unread.
func Assistants() *mcp.Plugin[models.User] {
	return mcp.New[models.User]().Resources("companies", "categories")
}
