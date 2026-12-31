package apiv3

type ProjectCommandsEntry struct {
	Project  string           `json:"project"`
	Folder   string           `json:"folder"`
	Commands []ProjectCommand `json:"commands"`
}
