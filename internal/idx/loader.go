package idx

import (
	"fmt"

	"github.com/naufalmumtazid/a2fs/pkg/xbrl"
)

func ParseXBRL(targets []xbrl.ReportTarget) {
	reports := xbrl.ScrapeMultipleReport(targets)
	for i := range reports {
		fmt.Printf("Report %v : %v", i, reports[i])
	}
}
