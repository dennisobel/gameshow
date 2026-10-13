package live

// A seat held by the computer plays through exactly the same Lock call as a
// person: it presses one of the same buttons, is held to the same clock and is
// scored by the same rules. It is labelled as the computer everywhere a player
// can see it; nothing pretends it is somebody else.

type botLevel struct {
	accuracy float64 // chance of reaching for the best answer still hidden
	minMS    int64
	maxMS    int64
	giveUp   float64 // chance of not answering at all
}

// Reading five buttons and pressing one takes a person a couple of seconds, so
// these are paced to be beatable: slower than a sharp player at the easy end,
// faster than most people at the top.
var botLevels = map[string]botLevel{
	"easy":   {accuracy: 0.40, minMS: 4200, maxMS: 9000, giveUp: 0.10},
	"medium": {accuracy: 0.58, minMS: 3000, maxMS: 6500, giveUp: 0.06},
	"hard":   {accuracy: 0.74, minMS: 2100, maxMS: 4800, giveUp: 0.03},
	"insane": {accuracy: 0.90, minMS: 1300, maxMS: 3000, giveUp: 0.01},
}

type botPlan struct {
	At           int64
	Option       int
	ChoosingFrom int64
}

// planBots decides which button each computer-held seat will press in the window
// that just opened, and when. Called when a face-off or a reply window starts.
func (e *Engine) planBots(steal bool, now int64) {
	r := e.round
	for seat := 0; seat < 2; seat++ {
		r.bot[seat] = nil
		if e.human[seat] || !e.seated[seat] || r.hasSub(seat) {
			continue
		}
		if steal && seat != r.StealBy {
			continue
		}
		r.bot[seat] = e.planBot(steal, now)
	}
}

func (e *Engine) planBot(steal bool, now int64) *botPlan {
	level, ok := botLevels[e.difficulty]
	if !ok {
		level = botLevels["medium"]
	}
	r := e.round
	if e.rng.Float64() < level.giveUp {
		return nil
	}
	option := e.botChoice(r, level.accuracy)
	if option < 0 {
		return nil
	}

	hi := min(level.maxMS, max(level.minMS+500, r.Duration-1200))
	delay := level.minMS + e.rng.Int64N(max(1, hi-level.minMS))
	if steal {
		// A reply is a short window; never schedule past the end of it.
		delay = min(delay, max(800, r.Duration-1500))
	}
	lead := min(1800, delay*6/10)
	return &botPlan{At: now + delay, Option: option, ChoosingFrom: now + delay - lead}
}

// botChoice picks a button. With the level's accuracy it is the best answer
// still hidden. Otherwise it is one of the others, the popular ones more often:
// a person who half knows the answer reaches for something plausible, not for
// the bottom of the board.
func (e *Engine) botChoice(r *RoundState, accuracy float64) int {
	var open []int // board slots nobody has locked, best first
	for i := range r.Tiles {
		if !r.taken(i) {
			open = append(open, i)
		}
	}
	if len(open) == 0 {
		return -1
	}
	tile := open[0]
	if rest := open[1:]; len(rest) > 0 && e.rng.Float64() >= accuracy {
		total := 0
		for _, i := range rest {
			total += max(1, r.Def.Answers[i].Points)
		}
		roll := e.rng.IntN(total)
		for _, i := range rest {
			roll -= max(1, r.Def.Answers[i].Points)
			if roll < 0 {
				tile = i
				break
			}
		}
	}
	return r.optionOf(tile)
}

// optionOf finds the button that stands for a board slot, or -1.
func (r *RoundState) optionOf(tile int) int {
	for option, t := range r.Options {
		if t == tile {
			return option
		}
	}
	return -1
}
