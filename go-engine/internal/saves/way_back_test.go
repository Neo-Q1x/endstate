package saves

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"testing"
	"time"
)

// history remembers what each save was built on, and forgets nothing.
type history struct {
	nodes map[string]Save
	again map[string]string // the entry that a kept file has now, by its earlier ID
}

func (h history) note(l List, id string) {
	h.nodes[id], _ = l.find(id)
}

func (h history) before(l List, id string) string {
	id = h.nodes[id].Before
	for h.again[id] != "" {
		if _, listed := l.find(id); listed {
			break
		}
		id = h.again[id]
	}
	return id
}

// Saves leave the list, and files that the person keeps again come back into it. From each save that is
// kept, the way back leads to the same one as in a history that forgets nothing. An undo takes back one.
func TestTheWayBackForgetsNothing(t *testing.T) {
	did := map[string]int{}
	for seed := range int64(6) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			r, s := rand.New(rand.NewSource(seed)), newStore(t)
			h := history{map[string]Save{}, map[string]string{}}
			var files []NewSave
			returned := false // the file of an entry that had left the list was kept again: the list knew nothing of it
			keepFile := func(n NewSave) {
				list := read(t, s)
				old, _ := list.OfFile(n.PersonHash)
				list, err := s.Add(list, n, list.Notes)
				ok(t, err)
				now, _ := list.OfFile(n.PersonHash)
				if old.ID != "" && old.ID != now.ID {
					h.again[old.ID] = now.ID
					did["again with another ID"]++
				}
				h.note(list, now.ID)
			}
			hand := func(at int) {
				n := NewSave{Kind: ByHand, At: minute(at), File: source(t, fmt.Sprint("hand", len(files))), PersonHash: fmt.Sprint(len(files))}
				files = append(files, n)
				keepFile(n)
			}
			hand(0)
			for step := range 150 {
				at, list := 2*step+2, read(t, s)
				switch p := r.Intn(100); {
				case p < 6:
					hand(at)
				case p < 10:
					hand(r.Intn(at)/2*2 + 1)
				case p < 18:
					n := files[r.Intn(len(files))]
					old, kept := list.OfFile(n.PersonHash)
					if !kept {
						returned = returned || old.ID == ""
						keepFile(n)
						did["again"]++
					}
				case p < 27 && list.CanUndo():
					current, _ := list.CurrentSave()
					list, err := s.Undo(list, list.Current, minute(at))
					ok(t, err)
					equal(t, "undone to", list.Current, current.Before)
					did["undone"]++
				case p < 37:
					for _, i := range r.Perm(len(list.Saves)) {
						if id := list.Saves[i].ID; list.CanGoBack(id) {
							_, err := s.GoBack(list, list.Current, id, minute(at))
							ok(t, err)
							did["gone back"]++
							break
						}
					}
				default:
					n := NewSave{Kind: []Kind{Automatic, Automatic, Update, Answer}[r.Intn(4)], At: minute(at), File: source(t, fmt.Sprint("other", at))}
					if r.Intn(15) == 0 {
						n.NotChecked = json.RawMessage(`{}`)
					}
					list, err := s.Add(list, n, list.Notes)
					ok(t, err)
					h.note(list, list.Current)
				}

				list = read(t, s)
				whole(t, s, list)
				if len(list.Saves) == maxSaves {
					did["full"]++
				}
				for _, save := range list.Saves {
					if !save.hasFiles() {
						continue
					}
					want := save.ID
					for node := h.nodes[want]; want != "" && node.Kind != ByHand && len(node.NotChecked) == 0; node = h.nodes[want] {
						want = h.before(list, want)
					}
					equal(t, fmt.Sprintf("step %d: what %s says of settings", step, save.ID), list.LastOfSettings(save).ID, want)
				}
				for then := 0; then <= at && !returned; then += 3 {
					want := list.Current
					for range len(h.nodes) + 1 { // two saves from one second can lead to each other
						if want == "" {
							break
						}
						if save, _ := list.find(want); save.File != nil && !save.MadeAt.After(minute(then)) {
							break
						}
						want = h.before(list, want)
					}
					got, _ := list.CurrentAt(minute(then), time.Time{})
					equal(t, fmt.Sprintf("step %d: the current one at %d", step, then), got.ID, want)
				}
			}
		})
	}
	for _, what := range []string{"again", "again with another ID", "undone", "gone back", "full"} {
		if did[what] == 0 {
			t.Errorf("no walk had %q, so this proves less: %v", what, did)
		}
	}
	t.Log(did)
}

// The entry that a save was led to can leave the list too.
func TestLeadMovesALinkAgain(t *testing.T) {
	list := List{Saves: []Save{{ID: "d", Before: "c"}, {ID: "c", Before: "x", Past: "b"}, {ID: "a"}}}
	list.lead("b", "a")
	equal(t, "moved again", list.Saves[1].Past, "a")
	equal(t, "another one", list.Saves[0].Past, "")
}
