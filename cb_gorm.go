package msm

import (
	"encoding/json"
	"reflect"
	"time"
)

type FsmHistory struct {
	Id         int64  `gorm:"primaryKey;autoIncrement"`
	Fsm        string `gorm:"index:idx_fsm_histories_fsmid"`
	SequenceId int64  `gorm:"index:idx_fsm_histories_fsmid"`
	Source     string
	Event      string
	Message    string `gorm:"type:json"`
	Processed  bool   `gorm:"index;default:true;not null"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type CbGorm struct {
	Manager     *FSMManager
	TablePrefix string
}

func (c *CbGorm) NoTransition(fi *FSMInstance, state State, source string, event Event) {
	// ToDo: Log?
}

func (c *CbGorm) ChangeState(fi *FSMInstance, state State, source string, event Event, newState State) {
	scopeHistory := c.Manager.DB

	tp := reflect.TypeOf(event)
	if tp.Kind() != reflect.Ptr {
		fi.Log().Sugar().Errorf("Event should be a pointer: %s", tp.Name())
	}

	msg, _ := json.Marshal(event)

	resp := FsmHistory{
		Fsm:        fi.Manager.Name,
		SequenceId: fi.Id,
		Source:     source,
		Event:      tp.Elem().String(),
		Message:    string(msg),
		Processed:  true, // ToDo
	}

	err := scopeHistory.Save(&resp).Error
	if err != nil {
		fi.Log().Sugar().Errorf("Can't save history: '%s'", err)
	}
}

func (c *CbGorm) AutoMigrate() error {
	return c.Manager.DB.AutoMigrate(&FsmHistory{})
}

func (c *CbGorm) Replay(id FsmID) {
	/*
		result := make(map[int64]*Fsm)

		var fsmRows []TableFsm
		f.DB.Scopes(TableFsmName(f.TablePrefix)).Where("final = False").Where("fsm = ?", fm.Name).Find(&fsmRows)
		for _, fsmRow := range fsmRows {
			fsm := fm.NewFSM()

			for _, cbI := range fsm.Callbacks {
				switch cb := cbI.(type) {
				case *CbGorm:
					cb.SequenceId = fsmRow.SequenceId
				}
			}

			var responseRows []TableFsmHistory
			f.DB.Scopes(TableFsmHistoryName(f.TablePrefix)).Where("sequence_id = ?", fsmRow.SequenceId).Find(&responseRows)

			fmt.Printf("\nLoading fsm id=%v state=%v fsm: %v\n", fsmRow.SequenceId, fsm.CurrentState, fsm)

			for _, responseRow := range responseRows {

				evType := reflect2.TypeByName(responseRow.Event)
				event := evType.New()
				json.Unmarshal([]byte(responseRow.Message), event)

				// FSM is running in their own GOroutine, but loading process is special: process synchronously
				fsm.iProcess(Response{
					Source: responseRow.Source,
					Event:  event,
				})
				fmt.Printf("Processed %v -> %v\n", responseRow, fsm.CurrentState)
			}

			result[fsmRow.SequenceId] = fsm

			fmt.Printf("Loaded fsm id=%v state=%v fsm: %v\n", fsmRow.SequenceId, fsm.CurrentState, fsm)
		}

		return result
	*/
}
