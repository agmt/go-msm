package msm

import (
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

const defaultFsmTimeout = 60 * time.Second

type FSM struct {
	Manager *FSMManager

	Name      string
	Table     map[TransitionKey][]TransitionValue
	Terminals map[State]bool

	cancel       chan struct{}
	response     chan Response
	onTerminated map[FsmID][]TerminationCB

	storageFactory StorageFactory
	storageType    reflect.Type

	logger *zap.Logger

	DB *gorm.DB
}

func (f *FSM) SetTransition(transitions ...Transition) {
	table := make(map[TransitionKey][]TransitionValue)

	for _, transition := range transitions {
		_, exist := table[transition.TransitionKey]
		if exist {
			table[transition.TransitionKey] = append(table[transition.TransitionKey], transition.TransitionValue)
		} else {
			table[transition.TransitionKey] = make([]TransitionValue, 1)
			table[transition.TransitionKey][0] = transition.TransitionValue
		}
	}

	f.Table = table
}

func (f *FSM) SetTerminal(states ...State) {
	for _, state := range states {
		f.Terminals[state] = true
	}
}

func (f *FSM) CreateFSM() FsmID {
	fsm := f.NewFSM()
	f.SaveFSM(fsm)
	return fsm.ID()
}

func (f *FSM) NewFSM() *FSMInstance {
	fsm := &FSMInstance{
		FSMState: FSMState{
			Fsm:   f.Name,
			State: string(StartState),
		},
		Manager: f,
		Storage: reflect.ValueOf(f.storageFactory).Call([]reflect.Value{})[0],
	}

	return fsm
}

func (f *FSM) Start() {
	go f.run()
}

func (f *FSM) Stop() {
	close(f.cancel)
}

func (f *FSM) Sync() {
	ch := make(chan struct{})
	f.response <- Response{
		ID: FsmID{
			Fsm: f.Name,
			Id:  0,
		},
		Source: "ping",
		Event:  Ponger{ch: ch},
	}
	<-ch
}

func (f *FSM) IsTerminated(id FsmID) bool {
	fsm, _ := f.LoadFSM(id)
	if fsm != nil {
		return fsm.IsTerminated()
	}
	return false
}

func (f *FSM) CanProcessTransition(eventKey TransitionKey) bool {
	if eventKey.Event.Kind() != reflect.Ptr {
		eventKey.Event = reflect.PointerTo(eventKey.Event)
	}

	_, ok := f.Table[eventKey]
	return ok
}

func (f *FSM) CanProcess(id FsmID, e Event) bool {
	fi, _ := f.LoadFSM(id)
	if fi != nil {
		return f.CanProcessTransition(TransitionKey{
			State: State(fi.State),
			Event: reflect.TypeOf(e),
		})
	}
	return false
}

func (f *FSM) OnTerminated(id FsmID, cb TerminationCB) {
	f.onTerminated[id] = append(f.onTerminated[id], cb)
}

func (f *FSM) AutoMigrate() error {
	return f.DB.AutoMigrate(&FSMState{})
}

func (f *FSM) LoadFSM(id FsmID) (*FSMInstance, error) {
	var fsmRow FSMState
	var err error

	err = f.DB.
		Where("fsm = ?", id.Fsm).
		Where("id = ?", id.Id).
		First(&fsmRow).Error

	if err != nil {
		return nil, err
	}

	storage := reflect.ValueOf(f.storageFactory).Call([]reflect.Value{})[0]
	err = json.Unmarshal([]byte(fsmRow.Storage), storage.Interface())

	if err != nil {
		return nil, err
	}

	fsm := f.NewFSM()
	fsm.FSMState = fsmRow
	fsm.Storage = storage

	return fsm, nil
}

// Called after transition to save the fsm
func (fm *FSM) SaveFSM(fsm *FSMInstance) {
	storageBytes, err := json.Marshal(fsm.Storage.Interface())
	if err != nil {
		panic(fmt.Sprintf("Can't marshal storage: '%+v'", fsm.Storage.Interface()))
	}
	fsm.FSMState.Storage = string(storageBytes)

	if fsm.Id <= 0 {
		if fsm.State != string(StartState) {
			panic("")
		}
		err := fm.DB.Save(&fsm.FSMState).Error
		if err != nil {
			panic(fmt.Sprintf("Can't save to DB: %v, row: '%+v'", err, &fsm.FSMState))
		}
	}

	fm.DB.Save(&fsm.FSMState)
}

func (f *FSM) request(fsm *FSMInstance, dest string, request RequestPayload) {
	plugin, ok := f.Manager.Plugins[dest]
	if ok {
		plugin.Process(fsm, request)
	} else {
		fsm.iProcess(Response{
			Source: dest,
			Event:  DstNotFound{},
		})
	}
}

func (f *FSM) Process(id FsmID, src string, event Event) {
	f.response <- Response{
		ID:     id,
		Source: src,
		Event:  event,
	}
}

func (f *FSM) iProcess(response Response) {
	fsm, err := f.LoadFSM(response.ID)
	if fsm == nil {
		if response.ID.Id == 0 {
			close(response.Event.(Ponger).ch)
		}
		f.Log().Sugar().Errorf("Can't open fsm #%v: %s", response.ID, err)
		return
	}
	fsm.iProcess(response)

	if fsm.IsTerminated() {
		termCbs, ok := f.onTerminated[response.ID]
		if ok {
			for _, termCb := range termCbs {
				termCb(response.ID, State(fsm.State))
			}
			delete(f.onTerminated, response.ID)
		}
	}
}

func (f *FSM) FindNonTerminated(createdBefore time.Time) []FSMState {
	var stalledFsms []FSMState
	err := f.DB.
		Where("terminated = false").
		Where("fsm = ?", f.Name).
		Where("created_at < ?", createdBefore).
		Order("created_at").
		Find(&stalledFsms).Error
	if err != nil {
		f.Log().Sugar().Errorf("Can't select stalled fsms: %v", err)
	}
	return stalledFsms
}

func (f *FSM) run() {
	ticker := time.NewTicker(defaultFsmTimeout)
loop:
	for {
		select {
		case <-f.cancel:
			break loop
		case response := <-f.response:
			f.iProcess(response)
		case <-ticker.C:
			var stalledFsms []FsmID
			err := f.DB.Model(&FSMState{}).
				Where("terminated = false").
				Where("Fsm = ?", f.Name).
				Where("updated_at < ?", time.Now().Add(-defaultFsmTimeout)).
				Find(&stalledFsms).Error
			if err != nil {
				f.Log().Sugar().Errorf("Can't select stalled fsms: %v", err)
			}
			for _, stalledFsm := range stalledFsms {
				if f.CanProcess(stalledFsm, &None{}) {
					f.iProcess(Response{
						ID:     stalledFsm,
						Source: "internal",
						Event:  &None{},
					})
				} else if f.CanProcess(stalledFsm, &TimeoutEvent{}) {
					f.iProcess(Response{
						ID:     stalledFsm,
						Source: "timeout",
						Event:  &TimeoutEvent{},
					})
				}
			}
		}
	}

	for {
		select {
		case _, ok := <-f.response:
			if !ok {
				return
			}
		default:
			return
		}
	}
}

func (f *FSM) Log() *zap.Logger {
	return f.logger
}

func (f *FSM) WalkWithState(state string, yield any) error { // yield should be type `func(ID int64, s *FSMStorage) (cont bool)`, depending on storage type
	var fsms []FSMState
	err := f.DB.
		Where("terminated = false").
		Where("fsm = ?", f.Name).
		Where("state = ?", state).
		Order("id").
		Find(&fsms).Error
	if err != nil {
		return err
	}

	for _, fsm := range fsms {
		fi, err := f.LoadFSM(fsm.FsmID())
		if err != nil {
			return err
		}

		r := reflect.ValueOf(yield).Call([]reflect.Value{
			reflect.ValueOf(fsm.Id),
			fi.Storage,
		})
		cont := r[0].Bool()

		if !cont {
			break
		}
	}
	return nil
}
