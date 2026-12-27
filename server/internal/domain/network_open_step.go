package domain

type NetworkOpenStep string

const (
	NetworkOpenStepOpened       NetworkOpenStep = "opened"
	NetworkOpenStepDataReceived NetworkOpenStep = "data_received"
	NetworkOpenStepLibraryReady NetworkOpenStep = "library_ready"
	NetworkOpenStepSceneCreated NetworkOpenStep = "scene_created"
	NetworkOpenStepFirstImage   NetworkOpenStep = "first_image"
	NetworkOpenStepFirstTracks  NetworkOpenStep = "first_tracks"
)

var validNetworkOpenSteps = map[NetworkOpenStep]struct{}{
	NetworkOpenStepOpened:       {},
	NetworkOpenStepDataReceived: {},
	NetworkOpenStepLibraryReady: {},
	NetworkOpenStepSceneCreated: {},
	NetworkOpenStepFirstImage:   {},
	NetworkOpenStepFirstTracks:  {},
}

func IsValidNetworkOpenStep(step string) bool {
	_, ok := validNetworkOpenSteps[NetworkOpenStep(step)]
	return ok
}
