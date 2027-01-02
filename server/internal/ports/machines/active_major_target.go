package machines

import "odea/server/internal/domain"

type ActiveMajorTarget struct {
	MachineID    int64
	Machine      string
	Installation domain.Installation
}
