package postgres

import (
	"fmt"
	"strings"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
)

func getFileNameQuery(name string) (string, string) {
	if name == "" {
		return "", ""
	}
	name = fmt.Sprintf(`%%%s%%`, strings.ToLower(name))
	return `LOWER(file_name) LIKE :file_name`, name
}

func getFileOrderQuery(order, dir string) string {
	uniqueCols := []string{"file_name", "file_class", "file_format"}

	var col string
	switch order {
	case "name":
		col = "LOWER(file_name)"
	case "class":
		col = "file_class"
	case "format":
		col = "file_format"
	default:
		col = "time"
	}

	dq := dbutil.GetDirQuery(dir)
	keys := []string{fmt.Sprintf("%s %s", col, dq)}
	for _, uc := range uniqueCols {
		if uc != col {
			keys = append(keys, fmt.Sprintf("%s %s", uc, dq))
		}
	}

	return strings.Join(keys, ", ")
}

func getClassQuery(class string) string {
	if class == "" {
		return ""
	}
	return "file_class = :file_class"
}

func getFormatQuery(format string) string {
	if format == "" {
		return ""
	}
	return "file_format = :file_format"
}

func getThingQuery(thingID string) string {
	if thingID == "" {
		return ""
	}
	return "thing_id = :thing_id"
}

func getGroupQuery(groupID string) string {
	if groupID == "" {
		return ""
	}
	return "group_id = :group_id"
}
