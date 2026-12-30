package domain

type NetworkRedrawStep string

const (
	NetworkRedrawStepGraphRebuild    NetworkRedrawStep = "graph_rebuild"
	NetworkRedrawStepLayoutRecompute NetworkRedrawStep = "layout_recompute"
	NetworkRedrawStepTidyStart       NetworkRedrawStep = "tidy_start"
	NetworkRedrawStepTidyReaim       NetworkRedrawStep = "tidy_reaim"
	NetworkRedrawStepCameraReframe   NetworkRedrawStep = "camera_reframe"
	NetworkRedrawStepSceneReinit     NetworkRedrawStep = "scene_reinit"
)

var validNetworkRedrawSteps = map[NetworkRedrawStep]struct{}{
	NetworkRedrawStepGraphRebuild:    {},
	NetworkRedrawStepLayoutRecompute: {},
	NetworkRedrawStepTidyStart:       {},
	NetworkRedrawStepTidyReaim:       {},
	NetworkRedrawStepCameraReframe:   {},
	NetworkRedrawStepSceneReinit:     {},
}

func IsValidNetworkRedrawStep(step string) bool {
	_, ok := validNetworkRedrawSteps[NetworkRedrawStep(step)]
	return ok
}
