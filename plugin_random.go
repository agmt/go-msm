package msm

import (
	"math/rand"
)

const (
	pluginName = "generaterandom"
)

type PluginGenerateRandom struct {
	manager IFSMManager
	r       *rand.Rand
}

func NewPluginGenerateRandom(manager IFSMManager, seed int64) *PluginGenerateRandom {
	return &PluginGenerateRandom{
		manager: manager,
		r:       rand.New(rand.NewSource(seed)),
	}
}

type RandomRequest struct {
	Length int
}

type RandomResponse struct {
	Message []byte
}

func (p *PluginGenerateRandom) Process(fsm *FSMInstance, name string, request RequestPayload) {
	switch name {
	case "Generate":
		req := request.(*RandomRequest)
		bytes := make([]byte, req.Length)
		p.r.Read(bytes)
		p.manager.Process(fsm.ID(), pluginName, &RandomResponse{bytes})

	}
	p.manager.Process(fsm.ID(), pluginName, &ErrorResponse{"Wrong name"})
}
