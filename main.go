package main

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	MAX_ENEMIES               = 10
	SCREEN_WIDTH              = 120
	SCREEN_HEIGHT             = 30
	MAX_CONFETTI              = 500
	FLASH_DURATION            = 800 * time.Millisecond
	FLASH_INTERVAL            = 100 * time.Millisecond
	MAX_BROKEN_PIECES         = 10
	BOX_WIDTH                 = 10
	BOX_HEIGHT                = 5
	LEVEL_TRANSITION_DURATION = 2000 * time.Millisecond
	MAX_BOXES                 = 10
	MIN_BOXES                 = 3
	MAX_POWERUPS              = 5
	POWERUP_SPAWN_CHANCE      = 20 // 1 in 20 = 5%
	MAX_BLOOD_EFFECTS         = 200
	MAX_THROWN_BOXES          = 10
	SPECIAL_ENEMY_CHANCE      = 20 // 1 in 20 = 5%
	THROWN_BOX_BASE_W         = 4
	THROWN_BOX_BASE_H         = 2
	THROWN_BOX_GROW_RATE      = 0.07
	THROWN_BOX_MAX_SCALE      = 6.0
	THROWN_BOX_DAMAGE         = 15
	THROWN_BOX_COOLDOWN       = 3500 * time.Millisecond
	STARTING_LIVES            = 3
	BONUS_LIFE_SCORE          = 500
	EXTRA_LIFE_CHANCE         = 100 // 1 in 100 = 1%
)

// Powerup types
const (
	POWERUP_HEALTH      = 0
	POWERUP_SHOTGUN     = 1
	POWERUP_SCREENCLEAR = 2
	POWERUP_EXTRA_LIFE  = 3
)

type Enemy struct {
	X                int
	Y                int
	Active           bool
	Exploding        bool
	ExplodeStart     time.Time
	EnemyType        int
	Shooting         bool
	LastShootChange  time.Time
	Flashing         bool
	FlashCount       int
	ClickX           int
	ClickY           int
	RemovedParts     [3][3]bool
	Moving           bool
	TargetX          int
	TargetY          int
	LastMoveChange   time.Time
	BoxIndex         int
	DamageFlash      bool
	DamageFlashStart time.Time
	LastDamageTime   time.Time
	Headshot         bool
	HeadshotStart    time.Time
	LastThrow        time.Time
	HitsTaken        int
}

type ThrownBox struct {
	CenterX  float64
	CenterY  float64
	Scale    float64
	Active   bool
	OwnerIdx int
}

func (b ThrownBox) bounds() (int, int, int, int) {
	w := int(float64(THROWN_BOX_BASE_W) * b.Scale)
	h := int(float64(THROWN_BOX_BASE_H) * b.Scale)
	if w < 2 {
		w = 2
	}
	if h < 2 {
		h = 2
	}
	x := int(b.CenterX) - w/2
	y := int(b.CenterY) - h/2
	return x, y, w, h
}

type BrokenPiece struct {
	X           float64
	Y           float64
	Vx          float64
	Vy          float64
	Char        byte
	Active      bool
	Life        int
	GroundLevel float64
}

type Confetti struct {
	X           float64
	Y           float64
	Vx          float64
	Vy          float64
	Active      bool
	Symbol      byte
	Life        int
	Color       string // "red", "yellow", "white" for surface marking
	GroundLevel float64
}

type BloodEffect struct {
	X      float64
	Y      float64
	Vx     float64
	Vy     float64
	Active bool
	Life   int
}

type Powerup struct {
	X           int
	Y           int
	Type        int
	Active      bool
	SpawnTime   time.Time
}

type GameScreen struct {
	Width  int
	Height int
	Screen [SCREEN_HEIGHT][SCREEN_WIDTH]byte
}

type Model struct {
	gameScreen           GameScreen
	enemies              [MAX_ENEMIES]Enemy
	confetti             [MAX_CONFETTI]Confetti
	brokenPieces         [MAX_BROKEN_PIECES]BrokenPiece
	powerups             [MAX_POWERUPS]Powerup
	bloodEffects         [MAX_BLOOD_EFFECTS]BloodEffect
	thrownBoxes          [MAX_THROWN_BOXES]ThrownBox
	touchedCells         [SCREEN_HEIGHT][SCREEN_WIDTH]string // Tracks marked surfaces
	score                int
	level                int
	lastLevelScore       int
	numBoxes             int
	boxPositions         [MAX_BOXES][2]int
	newBoxPositions      [MAX_BOXES][2]int
	levelTransitioning   bool
	levelTransitionStart time.Time
	mouseX               int
	mouseY               int
	playerHealth         int
	gameOver             bool
	gameStarted          bool
	termWidth            int
	termHeight           int
	killerEnemyIndex     int  // Index of enemy that killed the player (-1 if none)
	shotgunAmmo          int  // Number of shotgun shots remaining
	screenFlash          bool // Single frame flash effect
	ammo                 int  // Current ammo (max 10)
	needsReload          bool // Whether player needs to reload
	lives                int
	lastBonusLifeScore   int // Last score threshold at which a bonus life was awarded
}

var enemyANormal = [3][4]byte{
	{' ', 'O', ' ', ' '},
	{'o', '|', ')', ' '},
	{'(', ' ', '\\', ' '},
}

var enemyAShooting = [3][4]byte{
	{' ', 'O', ' ', ' '},
	{'#', '|', ')', ' '},
	{'(', ' ', '\\', ' '},
}

var enemyBNormal = [3][4]byte{
	{' ', 'O', ' ', ' '},
	{'(', '|', 'o', ' '},
	{'/', ' ', ')', ' '},
}

var enemyBShooting = [3][4]byte{
	{' ', 'O', ' ', ' '},
	{'/', '|', '#', ' '},
	{'/', ' ', ')', ' '},
}

var enemyCNormal = [3][4]byte{
	{' ', '@', ' ', ' '},
	{'<', '=', '>', ' '},
	{'/', ' ', '\\', ' '},
}

var enemyCShooting = [3][4]byte{
	{' ', '@', ' ', ' '},
	{'<', '=', '*', ' '},
	{'/', ' ', '\\', ' '},
}

type tickMsg time.Time

func tick() tea.Cmd {
	return tea.Tick(50*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func initialModel() Model {
	m := Model{
		score:            0,
		level:            1,
		numBoxes:         5,
		playerHealth:     100,
		termWidth:        120, // Default, will be updated by WindowSizeMsg
		termHeight:       40,  // Default, will be updated by WindowSizeMsg
		killerEnemyIndex: -1,  // No killer enemy initially
		ammo:             10,  // Start with 10 ammo
		needsReload:      false,
		lives:            STARTING_LIVES,
	}
	m.initScreen()
	return m
}

func (m Model) Init() tea.Cmd {
	return tick()
}

func (m *Model) initScreen() {
	m.gameScreen.Width = SCREEN_WIDTH
	m.gameScreen.Height = SCREEN_HEIGHT

	for y := 0; y < SCREEN_HEIGHT; y++ {
		for x := 0; x < SCREEN_WIDTH; x++ {
			m.gameScreen.Screen[y][x] = ' '
		}
	}
}

func boxesOverlap(box1X, box1Y, box2X, box2Y int) bool {
	return !(box1X+BOX_WIDTH < box2X || box2X+BOX_WIDTH < box1X ||
		box1Y+BOX_HEIGHT < box2Y || box2Y+BOX_HEIGHT < box1Y)
}

func (m *Model) initBoxes() {
	m.numBoxes = MIN_BOXES + rand.Intn(MAX_BOXES-MIN_BOXES+1)

	maxAttempts := 100
	for b := 0; b < m.numBoxes; b++ {
		attempts := 0
		for {
			// Keep boxes at least 3 units from any edge
			boxX := 3 + rand.Intn(SCREEN_WIDTH-BOX_WIDTH-6) // -6 for 3 units on each side
			boxY := 3 + rand.Intn(SCREEN_HEIGHT-BOX_HEIGHT-6) // -6 for 3 units on top and bottom

			overlaps := false
			for i := 0; i < b; i++ {
				if boxesOverlap(boxX, boxY, m.boxPositions[i][0], m.boxPositions[i][1]) {
					overlaps = true
					break
				}
			}

			if !overlaps || attempts >= maxAttempts {
				m.boxPositions[b][0] = boxX
				m.boxPositions[b][1] = boxY
				break
			}
			attempts++
		}
	}
}

func (m *Model) drawLevel() {
	currentTime := time.Now()

	for y := 0; y < SCREEN_HEIGHT; y++ {
		for x := 0; x < SCREEN_WIDTH; x++ {
			m.gameScreen.Screen[y][x] = ' '
		}
	}

	// Draw ground line with touched cell coloring
	for x := 0; x < SCREEN_WIDTH; x++ {
		if m.touchedCells[SCREEN_HEIGHT-1][x] != "" {
			// Ground cell was touched - will be colored in rendering
		}
	}

	boxes := [5][10]byte{
		{'+', '-', '-', '-', '-', '-', '-', '-', '-', '+'},
		{'|', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', '|'},
		{'|', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', '|'},
		{'|', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', '|'},
		{'+', '-', '-', '-', '-', '-', '-', '-', '-', '+'},
	}

	if m.levelTransitioning {
		// Animate boxes sliding
		elapsed := currentTime.Sub(m.levelTransitionStart)
		progress := float64(elapsed) / float64(LEVEL_TRANSITION_DURATION)

		if progress < 0.5 {
			// Slide old boxes out to the left
			offset := int(float64(SCREEN_WIDTH) * progress * 2.0)
			for b := 0; b < m.numBoxes; b++ {
				startX := m.boxPositions[b][0] - offset
				startY := m.boxPositions[b][1]

				for i := 0; i < 5; i++ {
					for j := 0; j < 10 && startX+j < SCREEN_WIDTH; j++ {
						if startX+j >= 0 && startY+i >= 0 && startY+i < SCREEN_HEIGHT {
							m.gameScreen.Screen[startY+i][startX+j] = boxes[i][j]
						}
					}
				}
			}
		} else {
			// Slide new boxes in from the right
			slideProgress := (progress - 0.5) * 2.0
			offset := int(float64(SCREEN_WIDTH) * (1.0 - slideProgress))
			for b := 0; b < m.numBoxes && b < MAX_BOXES; b++ {
				startX := m.newBoxPositions[b][0] + offset
				startY := m.newBoxPositions[b][1]

				for i := 0; i < 5; i++ {
					for j := 0; j < 10 && startX+j < SCREEN_WIDTH; j++ {
						if startX+j >= 0 && startY+i >= 0 && startY+i < SCREEN_HEIGHT {
							m.gameScreen.Screen[startY+i][startX+j] = boxes[i][j]
						}
					}
				}
			}
		}
	} else {
		for b := 0; b < m.numBoxes; b++ {
			startX := m.boxPositions[b][0]
			startY := m.boxPositions[b][1]

			for i := 0; i < 5; i++ {
				for j := 0; j < 10 && startX+j < SCREEN_WIDTH; j++ {
					if startY+i >= 0 && startY+i < SCREEN_HEIGHT {
						m.gameScreen.Screen[startY+i][startX+j] = boxes[i][j]
					}
				}
			}
		}
	}
}

func enemiesOverlap(e1X, e1Y, e2X, e2Y int) bool {
	return !(e1X+3 < e2X || e2X+3 < e1X ||
		e1Y+3 < e2Y || e2Y+3 < e1Y)
}

func (m *Model) initEnemies() {
	now := time.Now()
	for i := 0; i < MAX_ENEMIES; i++ {
		// Spawn enemies from behind boxes (to the right of boxes)
		boxIdx := rand.Intn(m.numBoxes)
		baseX := m.boxPositions[boxIdx][0]
		baseY := m.boxPositions[boxIdx][1]

		// Try to spawn to the right of the box first, but if that would go off screen, spawn to the left
		offsetY := -2 + rand.Intn(5) // Slight vertical variation

		// Try right side first
		spawnXRight := baseX + BOX_WIDTH + 1 + rand.Intn(5)
		spawnXLeft := baseX - 4 - rand.Intn(5) // Spawn to the left of the box

		var targetX, targetY int

		// Check if right side would be on screen
		if spawnXRight+3 < SCREEN_WIDTH {
			targetX = spawnXRight
		} else if spawnXLeft >= 0 {
			// Right side would go off screen, try left side
			targetX = spawnXLeft
		} else {
			// Both sides would go off screen, clamp to screen bounds
			if spawnXRight+3 >= SCREEN_WIDTH {
				targetX = SCREEN_WIDTH - 3
			} else {
				targetX = 0
			}
		}

		targetY = baseY + offsetY

		// Clamp Y to screen bounds
		if targetY < 0 {
			targetY = 0
		}
		if targetY >= SCREEN_HEIGHT-3 {
			targetY = SCREEN_HEIGHT - 3
		}

		// Set enemy position directly (behind box)
		m.enemies[i].X = targetX
		m.enemies[i].Y = targetY
		m.enemies[i].Active = false // Start with no enemies active
		m.enemies[i].Exploding = false
		m.enemies[i].EnemyType = rand.Intn(2)
		m.enemies[i].Shooting = false
		m.enemies[i].LastShootChange = now
		m.enemies[i].Flashing = false
		m.enemies[i].FlashCount = 0
		m.enemies[i].DamageFlash = false
		m.enemies[i].LastDamageTime = now
		m.enemies[i].HitsTaken = 0
		// Chance to start moving around after spawning
		if rand.Intn(20) == 0 {
			m.enemies[i].Moving = true
			// Try to pick a target near the box, but ensure it's on screen
			baseX := m.boxPositions[boxIdx][0]
			baseY := m.boxPositions[boxIdx][1]
			targetX := baseX + BOX_WIDTH + rand.Intn(10) - 5
			targetY := baseY + rand.Intn(5) - 2

			// If target would go off screen on right, try left side
			if targetX+3 >= SCREEN_WIDTH {
				targetX = baseX - 4 - rand.Intn(5)
			}

			// Clamp to screen bounds
			if targetX < 0 {
				targetX = 0
			}
			if targetX >= SCREEN_WIDTH-3 {
				targetX = SCREEN_WIDTH - 3
			}
			if targetY < 0 {
				targetY = 0
			}
			if targetY >= SCREEN_HEIGHT-3 {
				targetY = SCREEN_HEIGHT - 3
			}
			m.enemies[i].TargetX = targetX
			m.enemies[i].TargetY = targetY
		} else {
			m.enemies[i].Moving = false
		}
		m.enemies[i].BoxIndex = boxIdx
		m.enemies[i].LastMoveChange = now
		// Clear removed parts
		for row := 0; row < 3; row++ {
			for col := 0; col < 3; col++ {
				m.enemies[i].RemovedParts[row][col] = false
			}
		}
	}

	for i := 0; i < MAX_CONFETTI; i++ {
		m.confetti[i].Active = false
	}
}

func (m *Model) spawnConfetti(x, y int, count int, color string, groundLevel float64) {
	spawned := 0

	for i := 0; i < MAX_CONFETTI && spawned < count; i++ {
		if !m.confetti[i].Active {
			m.confetti[i].X = float64(x)
			m.confetti[i].Y = float64(y)

			// Dense cloud explosion - particles stay near impact point
			angle := rand.Float64() * 6.28
			speed := 0.5 + rand.Float64()*1.0 // Speed between 0.5 and 1.5 (concentrated)
			m.confetti[i].Vx = math.Cos(angle) * speed
			m.confetti[i].Vy = math.Sin(angle) * speed

			m.confetti[i].Active = true
			m.confetti[i].Life = 30 // 30 frames lifetime
			m.confetti[i].Color = color
			m.confetti[i].GroundLevel = groundLevel

			// Use varied particle symbols
			symbolChoice := rand.Intn(4)
			switch symbolChoice {
			case 0:
				m.confetti[i].Symbol = ','
			case 1:
				m.confetti[i].Symbol = '.'
			case 2:
				m.confetti[i].Symbol = '*'
			default:
				m.confetti[i].Symbol = '\''
			}

			spawned++
		}
	}
}

func (m *Model) spawnRicochetParticles(x, y int) {
	count := 4 + rand.Intn(4)
	spawned := 0

	for i := 0; i < MAX_CONFETTI && spawned < count; i++ {
		if !m.confetti[i].Active {
			m.confetti[i].X = float64(x)
			m.confetti[i].Y = float64(y)

			// Small ricochet pattern - fast tight puff
			speed := 1.4 + rand.Float64()*0.8 // Speed between 1.4 and 2.2
			m.confetti[i].Vx = speed * (rand.Float64()*2 - 1)
			m.confetti[i].Vy = speed * (rand.Float64()*2 - 1)

			m.confetti[i].Active = true
			m.confetti[i].Life = 5 // Short life so particles stay near click
			m.confetti[i].Color = "yellow"
			m.confetti[i].Symbol = '.'
			m.confetti[i].GroundLevel = float64(SCREEN_HEIGHT - 1)

			spawned++
		}
	}
}

func (m *Model) spawnBoxParticles(x, y int, groundLevel float64) {
	count := 6 + rand.Intn(6)
	spawned := 0

	for i := 0; i < MAX_CONFETTI && spawned < count; i++ {
		if !m.confetti[i].Active {
			m.confetti[i].X = float64(x)
			m.confetti[i].Y = float64(y)

			// Box debris pattern - localized cloud
			speed := 0.6 + rand.Float64()*0.8 // Speed between 0.6 and 1.4 (localized)
			m.confetti[i].Vx = speed * (rand.Float64()*2 - 1)
			m.confetti[i].Vy = speed * (rand.Float64()*2 - 1)

			m.confetti[i].Active = true
			m.confetti[i].Life = 30 // 30 frames lifetime
			m.confetti[i].Color = "white"
			m.confetti[i].GroundLevel = groundLevel

			// Mix of debris symbols
			if rand.Intn(4) == 0 {
				m.confetti[i].Symbol = '*'
			} else {
				m.confetti[i].Symbol = '.'
			}

			spawned++
		}
	}
}

func (m *Model) activateHealthPowerup() {
	m.playerHealth += 25
	if m.playerHealth > 100 {
		m.playerHealth = 100
	}
}

func (m *Model) activateExtraLifePowerup() {
	m.lives++
}

// consumeLife is called when playerHealth hits 0. Returns true if the player
// survived (a life was spent, health restored), false if it was the final life
// and the game is over.
func (m *Model) consumeLife(killerIdx int) bool {
	m.lives--
	if m.lives > 0 {
		m.playerHealth = 100
		return true
	}
	m.lives = 0
	m.gameOver = true
	m.killerEnemyIndex = killerIdx
	return false
}

func (m *Model) awardBonusLives() {
	for m.score-m.lastBonusLifeScore >= BONUS_LIFE_SCORE {
		m.lives++
		m.lastBonusLifeScore += BONUS_LIFE_SCORE
	}
}

func (m *Model) activateShotgunPowerup() {
	m.shotgunAmmo = 10
}

func (m *Model) activateScreenClearPowerup() {
	// Trigger screen flash effect
	m.screenFlash = true

	for i := 0; i < MAX_THROWN_BOXES; i++ {
		if m.thrownBoxes[i].Active {
			m.breakThrownBox(i)
		}
	}

	// Destroy all active enemies and give points for each sprite part
	for i := 0; i < MAX_ENEMIES; i++ {
		if m.enemies[i].Active {
			// Count all sprite parts and give points
			var sprite [3][4]byte
			switch m.enemies[i].EnemyType {
			case 0:
				if m.enemies[i].Shooting {
					sprite = enemyAShooting
				} else {
					sprite = enemyANormal
				}
			case 2:
				if m.enemies[i].Shooting {
					sprite = enemyCShooting
				} else {
					sprite = enemyCNormal
				}
			default:
				if m.enemies[i].Shooting {
					sprite = enemyBShooting
				} else {
					sprite = enemyBNormal
				}
			}

			// Count all non-space characters in sprite
			for row := 0; row < 3; row++ {
				for col := 0; col < 3; col++ {
					if sprite[row][col] != ' ' && !m.enemies[i].RemovedParts[row][col] {
						m.score += 3 // 3 points per sprite part

						// Create broken pieces for visual effect
						pieceIdx := -1
						for j := 0; j < MAX_BROKEN_PIECES; j++ {
							if !m.brokenPieces[j].Active {
								pieceIdx = j
								break
							}
						}

						if pieceIdx >= 0 {
							m.brokenPieces[pieceIdx].X = float64(m.enemies[i].X + col)
							m.brokenPieces[pieceIdx].Y = float64(m.enemies[i].Y + row)
							m.brokenPieces[pieceIdx].Vx = (rand.Float64() - 0.5) * 2.0 // Small horizontal spread
							m.brokenPieces[pieceIdx].Vy = -1.0 - rand.Float64()*0.5 // Small upward velocity
							m.brokenPieces[pieceIdx].Char = sprite[row][col]
							m.brokenPieces[pieceIdx].Active = true
							m.brokenPieces[pieceIdx].Life = 30 // 30 frames
							m.brokenPieces[pieceIdx].GroundLevel = float64(m.enemies[i].Y + 2)

							// Spawn red particles at broken piece location
							partX := m.enemies[i].X + col
							partY := m.enemies[i].Y + row
							groundLevel := float64(m.enemies[i].Y + 2)
							m.spawnConfetti(partX, partY, 10, "red", groundLevel)
						}

						// Mark part as removed
						m.enemies[i].RemovedParts[row][col] = true
					}
				}
			}

			// Start enemy explosion
			m.enemies[i].Exploding = true
			m.enemies[i].Flashing = true
			m.enemies[i].FlashCount = 0
			m.enemies[i].ExplodeStart = time.Now()
		}
	}
}

func (m *Model) spawnLevelStartPowerups() {
	// Spawn 1-3 powerups at level start
	numPowerups := 1 + rand.Intn(3) // 1, 2, or 3 powerups

	for p := 0; p < numPowerups; p++ {
		// Find an empty powerup slot
		for i := 0; i < MAX_POWERUPS; i++ {
			if !m.powerups[i].Active {
				// Find a clear position away from boxes and other powerups
				maxAttempts := 50
				for attempt := 0; attempt < maxAttempts; attempt++ {
					x := 5 + rand.Intn(SCREEN_WIDTH-10)
					y := 5 + rand.Intn(SCREEN_HEIGHT-10)

					// Check if position is clear of boxes
					clearOfBoxes := true
					for b := 0; b < m.numBoxes; b++ {
						boxX := m.boxPositions[b][0]
						boxY := m.boxPositions[b][1]
						if x >= boxX-3 && x <= boxX+BOX_WIDTH+3 &&
							y >= boxY-3 && y <= boxY+BOX_HEIGHT+3 {
							clearOfBoxes = false
							break
						}
					}

					// Check if position is clear of other powerups
					clearOfPowerups := true
					for other := 0; other < MAX_POWERUPS; other++ {
						if m.powerups[other].Active {
							if x >= m.powerups[other].X-4 && x <= m.powerups[other].X+4 &&
								y >= m.powerups[other].Y-3 && y <= m.powerups[other].Y+3 {
								clearOfPowerups = false
								break
							}
						}
					}

					// Ensure powerup is in a good open area
					inGoodArea := x >= 8 && x <= SCREEN_WIDTH-8 && y >= 3 && y <= SCREEN_HEIGHT-3

					if clearOfBoxes && clearOfPowerups && inGoodArea {
						m.powerups[i].X = x
						m.powerups[i].Y = y
						if rand.Intn(EXTRA_LIFE_CHANCE) == 0 {
							m.powerups[i].Type = POWERUP_EXTRA_LIFE
						} else {
							m.powerups[i].Type = rand.Intn(3) // Health / shotgun / screen clear
						}
						m.powerups[i].Active = true
						m.powerups[i].SpawnTime = time.Now()
						break
					}
				}
				break
			}
		}
	}
}

func (m *Model) checkLevelAdvancement() {
	// Check if we should advance to next level
	// Advance every (level * 100) points
	pointsNeeded := m.level * 100
	if m.score-m.lastLevelScore >= pointsNeeded {
		// Check if there are any active particles or broken pieces
		hasActiveParticles := false
		for i := 0; i < MAX_CONFETTI; i++ {
			if m.confetti[i].Active {
				hasActiveParticles = true
				break
			}
		}
		if !hasActiveParticles {
			for i := 0; i < MAX_BROKEN_PIECES; i++ {
				if m.brokenPieces[i].Active {
					hasActiveParticles = true
					break
				}
			}
		}

		// Wait for particles to disappear before transitioning
		if hasActiveParticles {
			return
		}

		// Start level transition
		m.levelTransitioning = true
		m.levelTransitionStart = time.Now()
		m.level++
		m.lastLevelScore = m.score

		// Remove all active enemies
		for i := 0; i < MAX_ENEMIES; i++ {
			m.enemies[i].Active = false
			m.enemies[i].Exploding = false
		}

		// Clear all particles and powerups
		for i := 0; i < MAX_CONFETTI; i++ {
			m.confetti[i].Active = false
		}
		for i := 0; i < MAX_BROKEN_PIECES; i++ {
			m.brokenPieces[i].Active = false
		}
		for i := 0; i < MAX_POWERUPS; i++ {
			m.powerups[i].Active = false
		}

		// Generate new box positions (off-screen to the right)
		// Randomly determine number of boxes for new level
		m.numBoxes = MIN_BOXES + rand.Intn(MAX_BOXES-MIN_BOXES+1)
		for b := 0; b < m.numBoxes; b++ {
			maxAttempts := 100
			attempts := 0
			for {
				// Keep boxes at least 3 units from any edge
				boxX := 3 + rand.Intn(SCREEN_WIDTH-BOX_WIDTH-6) // -6 for 3 units on each side
				boxY := 3 + rand.Intn(SCREEN_HEIGHT-BOX_HEIGHT-6) // -6 for 3 units on top and bottom

				// Check overlap with existing new boxes
				overlaps := false
				for i := 0; i < b; i++ {
					if boxesOverlap(boxX, boxY, m.newBoxPositions[i][0], m.newBoxPositions[i][1]) {
						overlaps = true
						break
					}
				}

				if !overlaps || attempts >= maxAttempts {
					m.newBoxPositions[b][0] = boxX
					m.newBoxPositions[b][1] = boxY
					break
				}
				attempts++
			}
		}
	}

}

func (m *Model) updateLevelTransition() {
	if !m.levelTransitioning {
		return
	}

	elapsed := time.Now().Sub(m.levelTransitionStart)
	if elapsed >= LEVEL_TRANSITION_DURATION {
		// Transition complete
		m.levelTransitioning = false
		// Move new boxes to current positions
		for i := 0; i < m.numBoxes && i < MAX_BOXES; i++ {
			m.boxPositions[i][0] = m.newBoxPositions[i][0]
			m.boxPositions[i][1] = m.newBoxPositions[i][1]
		}
		// Reset health to 100 at start of new level
		m.playerHealth = 100
		for i := 0; i < MAX_THROWN_BOXES; i++ {
			m.thrownBoxes[i].Active = false
		}
		// Initialize enemies for new level
		m.initEnemies()
		// Spawn powerups for new level
		m.spawnLevelStartPowerups()
	}
}

func (m *Model) countActiveEnemies() int {
	count := 0
	for i := 0; i < MAX_ENEMIES; i++ {
		if m.enemies[i].Active {
			count++
		}
	}
	return count
}

func (m *Model) tryThrowBox(enemyIdx int) bool {
	for j := 0; j < MAX_THROWN_BOXES; j++ {
		if m.thrownBoxes[j].Active && m.thrownBoxes[j].OwnerIdx == enemyIdx {
			return false
		}
	}
	for j := 0; j < MAX_THROWN_BOXES; j++ {
		if !m.thrownBoxes[j].Active {
			m.thrownBoxes[j].CenterX = float64(m.enemies[enemyIdx].X + 1)
			m.thrownBoxes[j].CenterY = float64(m.enemies[enemyIdx].Y + 1)
			m.thrownBoxes[j].Scale = 1.0
			m.thrownBoxes[j].Active = true
			m.thrownBoxes[j].OwnerIdx = enemyIdx
			return true
		}
	}
	return false
}

func (m *Model) updateThrownBoxes() {
	for i := 0; i < MAX_THROWN_BOXES; i++ {
		if !m.thrownBoxes[i].Active {
			continue
		}
		m.thrownBoxes[i].Scale += THROWN_BOX_GROW_RATE
		if m.thrownBoxes[i].Scale >= THROWN_BOX_MAX_SCALE {
			if !m.gameOver && m.playerHealth > 0 {
				m.playerHealth -= THROWN_BOX_DAMAGE
				if m.playerHealth < 0 {
					m.playerHealth = 0
				}
				if m.playerHealth <= 0 {
					m.consumeLife(m.thrownBoxes[i].OwnerIdx)
				}
			}
			m.thrownBoxes[i].Active = false
		}
	}
}

func (m *Model) breakThrownBox(idx int) {
	bx, by, bw, bh := m.thrownBoxes[idx].bounds()
	centerX := bx + bw/2
	centerY := by + bh/2
	groundLevel := float64(by + bh - 1)
	m.spawnBoxParticles(centerX, centerY, groundLevel)
	m.thrownBoxes[idx].Active = false
	m.score += 5
}

func (m *Model) updateEnemies() {
	currentTime := time.Now()

	m.awardBonusLives()

	if !m.levelTransitioning {
		m.checkLevelAdvancement()
	}
	m.updateLevelTransition()

	for i := 0; i < MAX_ENEMIES; i++ {
		if m.enemies[i].Exploding {
			elapsed := currentTime.Sub(m.enemies[i].ExplodeStart)
			if elapsed > FLASH_DURATION {
				m.enemies[i].Active = false
				m.enemies[i].Exploding = false
				m.enemies[i].Flashing = false
			} else {
				// Update flash state
				flashPhase := int(elapsed / FLASH_INTERVAL)
				m.enemies[i].FlashCount = flashPhase
			}
		} else if m.enemies[i].Active {

			// Update damage flash
			if m.enemies[i].DamageFlash {
				flashElapsed := currentTime.Sub(m.enemies[i].DamageFlashStart)
				if flashElapsed > 300*time.Millisecond {
					m.enemies[i].DamageFlash = false
				}
			}

			// Update headshot display
			if m.enemies[i].Headshot {
				headshotElapsed := currentTime.Sub(m.enemies[i].HeadshotStart)
				if headshotElapsed > 1500*time.Millisecond {
					m.enemies[i].Headshot = false
				}
			}

			if currentTime.Sub(m.enemies[i].LastShootChange) > 500*time.Millisecond {
				m.enemies[i].Shooting = rand.Intn(3) == 0
				m.enemies[i].LastShootChange = currentTime
			}

			// Check if enemy is shooting and can damage player
			// Only damage once per shooting cycle
			if m.enemies[i].EnemyType != 2 && m.enemies[i].Shooting && !m.gameOver && m.playerHealth > 0 {
				// Check if this is a new shooting cycle
				shootElapsed := currentTime.Sub(m.enemies[i].LastShootChange)
				damageElapsed := currentTime.Sub(m.enemies[i].LastDamageTime)

				// Only check for damage when enemy just started shooting (within 100ms)
				// and hasn't damaged recently (at least 500ms since last damage)
				if shootElapsed < 100*time.Millisecond && damageElapsed > 500*time.Millisecond {
					// 30% chance to damage player
					if rand.Intn(10) < 3 {
						m.playerHealth -= 10
						if m.playerHealth < 0 {
							m.playerHealth = 0
						}
						// Flash enemy blue
						m.enemies[i].DamageFlash = true
						m.enemies[i].DamageFlashStart = currentTime
						m.enemies[i].LastDamageTime = currentTime

						// Check for game over
						if m.playerHealth <= 0 {
							m.consumeLife(i)
						}
					}
				}
			}

			if m.enemies[i].EnemyType == 2 && !m.gameOver && m.playerHealth > 0 {
				if currentTime.Sub(m.enemies[i].LastThrow) > THROWN_BOX_COOLDOWN {
					if m.tryThrowBox(i) {
						m.enemies[i].LastThrow = currentTime
						m.enemies[i].Shooting = true
						m.enemies[i].LastShootChange = currentTime
					}
				}
			}

			// Check if mouse is hovering over this enemy - 10% chance to move away
			if m.mouseX >= 0 && m.mouseY >= 0 && !m.enemies[i].Moving {
				if m.mouseX >= m.enemies[i].X && m.mouseX < m.enemies[i].X+3 &&
					m.mouseY >= m.enemies[i].Y && m.mouseY < m.enemies[i].Y+3 {
					if rand.Intn(20) == 0 {
						// Move away from cursor
						dx := m.enemies[i].X - m.mouseX
						dy := m.enemies[i].Y - m.mouseY
						// Normalize direction
						dist := math.Sqrt(float64(dx*dx + dy*dy))
						if dist > 0 {
							// Move away from cursor, but stay near the box
							boxIdx := m.enemies[i].BoxIndex
							baseX := m.boxPositions[boxIdx][0] + BOX_WIDTH
							baseY := m.boxPositions[boxIdx][1]

							// Calculate target away from cursor but near box
							targetX := m.enemies[i].X + int(float64(dx)/dist*10)
							targetY := m.enemies[i].Y + int(float64(dy)/dist*10)

							// Keep target near the box area
							if targetX < baseX {
								targetX = baseX
							}
							if targetX > baseX+15 {
								targetX = baseX + 15
							}
							if targetY < baseY-3 {
								targetY = baseY - 3
							}
							if targetY > baseY+3 {
								targetY = baseY + 3
							}

							// Ensure target is on screen
							if targetX < 0 {
								targetX = 0
							}
							if targetX >= SCREEN_WIDTH-3 {
								targetX = SCREEN_WIDTH - 3
							}
							if targetY < 0 {
								targetY = 0
							}
							if targetY >= SCREEN_HEIGHT-3 {
								targetY = SCREEN_HEIGHT - 3
							}

							m.enemies[i].TargetX = targetX
							m.enemies[i].TargetY = targetY
							m.enemies[i].Moving = true
							m.enemies[i].LastMoveChange = currentTime
						}
					}
				}
			}

			// Occasionally move behind box for cover
			if !m.enemies[i].Moving && currentTime.Sub(m.enemies[i].LastMoveChange) > 3*time.Second {
				if rand.Intn(5) == 0 { // 20% chance
					// Move to behind the box (to the right)
					boxIdx := m.enemies[i].BoxIndex
					targetX := m.boxPositions[boxIdx][0] + BOX_WIDTH + 2
					targetY := m.boxPositions[boxIdx][1] + rand.Intn(3) - 1

					// Ensure target is on screen
					if targetX >= 0 && targetX < SCREEN_WIDTH-3 {
						m.enemies[i].TargetX = targetX
						m.enemies[i].TargetY = targetY
						m.enemies[i].Moving = true
						m.enemies[i].LastMoveChange = currentTime
					}
				}
			}

			// Handle movement
			if m.enemies[i].Moving {
				// Move towards target
				dx := m.enemies[i].TargetX - m.enemies[i].X
				dy := m.enemies[i].TargetY - m.enemies[i].Y

				if dx != 0 {
					if dx > 0 {
						m.enemies[i].X++
					} else {
						m.enemies[i].X--
					}
				}
				if dy != 0 {
					if dy > 0 {
						m.enemies[i].Y++
					} else {
						m.enemies[i].Y--
					}
				}

				// Clamp enemy position to screen bounds (enemy sprite is 3x3)
				if m.enemies[i].X < 0 {
					m.enemies[i].X = 0
				}
				if m.enemies[i].X >= SCREEN_WIDTH-3 {
					m.enemies[i].X = SCREEN_WIDTH - 3
				}
				if m.enemies[i].Y < 0 {
					m.enemies[i].Y = 0
				}
				if m.enemies[i].Y >= SCREEN_HEIGHT-3 {
					m.enemies[i].Y = SCREEN_HEIGHT - 3
				}

				// Check if reached target
				if m.enemies[i].X == m.enemies[i].TargetX && m.enemies[i].Y == m.enemies[i].TargetY {
					m.enemies[i].Moving = false
					m.enemies[i].LastMoveChange = currentTime
				}
			}
		} else if !m.levelTransitioning && rand.Intn(300) == 0 {
			// Only spawn if we haven't reached the level limit and not transitioning
			activeCount := m.countActiveEnemies()
			if activeCount < m.level {
				// Respawn enemy from behind a random box
				// Try to find a position that doesn't overlap with other enemies
				maxSpawnAttempts := 20
				spawned := false

				for attempt := 0; attempt < maxSpawnAttempts && !spawned; attempt++ {
					boxIdx := rand.Intn(m.numBoxes)
					baseX := m.boxPositions[boxIdx][0]
					baseY := m.boxPositions[boxIdx][1]

					// Try to spawn to the right of the box first, but if that would go off screen, spawn to the left
					offsetY := -2 + rand.Intn(5) // Slight vertical variation

					// Try right side first
					spawnXRight := baseX + BOX_WIDTH + 1 + rand.Intn(5)
					spawnXLeft := baseX - 4 - rand.Intn(5) // Spawn to the left of the box

					var spawnX, spawnY int

					// Check if right side would be on screen
					if spawnXRight+3 < SCREEN_WIDTH {
						spawnX = spawnXRight
					} else if spawnXLeft >= 0 {
						// Right side would go off screen, try left side
						spawnX = spawnXLeft
					} else {
						// Both sides would go off screen, clamp to screen bounds
						if spawnXRight+3 >= SCREEN_WIDTH {
							spawnX = SCREEN_WIDTH - 3
						} else {
							spawnX = 0
						}
					}

					spawnY = baseY + offsetY

					// Clamp Y to screen bounds
					if spawnY < 0 {
						spawnY = 0
					}
					if spawnY >= SCREEN_HEIGHT-3 {
						spawnY = SCREEN_HEIGHT - 3
					}

					// Check for overlap with other active enemies
					overlaps := false
					for j := 0; j < MAX_ENEMIES; j++ {
						if j != i && m.enemies[j].Active {
							if enemiesOverlap(spawnX, spawnY, m.enemies[j].X, m.enemies[j].Y) {
								overlaps = true
								break
							}
						}
					}

					if !overlaps {
						// Ensure target position is always behind the box
						if spawnX < baseX+BOX_WIDTH {
							spawnX = baseX + BOX_WIDTH + 1
						}

						// Set enemy position directly (behind box)
						m.enemies[i].X = spawnX
						m.enemies[i].Y = spawnY
						m.enemies[i].Active = true
						m.enemies[i].Exploding = false
						enemyType := rand.Intn(2)
						if m.level >= 2 && rand.Intn(SPECIAL_ENEMY_CHANCE) == 0 {
							enemyType = 2
						}
						m.enemies[i].EnemyType = enemyType
						m.enemies[i].Shooting = rand.Intn(3) == 0
						m.enemies[i].LastShootChange = currentTime
						m.enemies[i].LastThrow = currentTime
						m.enemies[i].HitsTaken = 0
						m.enemies[i].Flashing = false
						m.enemies[i].FlashCount = 0
						m.enemies[i].DamageFlash = false
						m.enemies[i].LastDamageTime = currentTime

						// 10% chance to start moving around after spawning
						if rand.Intn(10) == 0 {
							m.enemies[i].Moving = true
							// Pick a random target position near the box
							baseX := m.boxPositions[boxIdx][0]
							baseY := m.boxPositions[boxIdx][1]
							targetX := baseX + BOX_WIDTH + rand.Intn(10) - 5
							targetY := baseY + rand.Intn(5) - 2

							// If target would go off screen on right, try left side
							if targetX+3 >= SCREEN_WIDTH {
								targetX = baseX - 4 - rand.Intn(5)
							}

							// Clamp to screen bounds
							if targetX < 0 {
								targetX = 0
							}
							if targetX >= SCREEN_WIDTH-3 {
								targetX = SCREEN_WIDTH - 3
							}
							if targetY < 0 {
								targetY = 0
							}
							if targetY >= SCREEN_HEIGHT-3 {
								targetY = SCREEN_HEIGHT - 3
							}
							m.enemies[i].TargetX = targetX
							m.enemies[i].TargetY = targetY
						} else {
							m.enemies[i].Moving = false
						}
						m.enemies[i].BoxIndex = boxIdx
						m.enemies[i].LastMoveChange = currentTime
						// Clear removed parts
						for row := 0; row < 3; row++ {
							for col := 0; col < 3; col++ {
								m.enemies[i].RemovedParts[row][col] = false
							}
						}
						spawned = true
					}
				}
			}
		}
	}

	// Update broken pieces
	for i := 0; i < MAX_BROKEN_PIECES; i++ {
		if m.brokenPieces[i].Active {
			// Decrement life
			m.brokenPieces[i].Life--
			if m.brokenPieces[i].Life <= 0 {
				m.brokenPieces[i].Active = false
				continue
			}

			// Apply stronger gravity
			m.brokenPieces[i].Vy += 0.25

			// Update position
			deltaTime := 1.0
			m.brokenPieces[i].X += m.brokenPieces[i].Vx * deltaTime
			m.brokenPieces[i].Y += m.brokenPieces[i].Vy * deltaTime

			// Keep broken pieces on screen (don't let them fly off top)
			if m.brokenPieces[i].Y < 0 {
				m.brokenPieces[i].Y = 0
				m.brokenPieces[i].Vy = 0.5 // Small downward velocity
			}

			// Check for ground collision at enemy sprite bottom
			if m.brokenPieces[i].Y >= m.brokenPieces[i].GroundLevel {
				m.brokenPieces[i].Y = m.brokenPieces[i].GroundLevel

				// Bounce with energy loss
				if m.brokenPieces[i].Vy > 0.5 {
					m.brokenPieces[i].Vy = -m.brokenPieces[i].Vy * 0.4
					m.brokenPieces[i].Vx *= 0.8
				} else {
					// Stop bouncing and settle
					m.brokenPieces[i].Vy = 0
					m.brokenPieces[i].Vx *= 0.85
				}
			}

			// Apply friction to settled pieces
			if math.Abs(m.brokenPieces[i].Vy) < 0.1 {
				m.brokenPieces[i].Vx *= 0.9
			}
		}
	}

	// Update confetti particles
	for i := 0; i < MAX_CONFETTI; i++ {
		if m.confetti[i].Active {
			// Decrement life
			m.confetti[i].Life--
			if m.confetti[i].Life <= 0 {
				m.confetti[i].Active = false
				continue
			}

			// Apply stronger gravity (but not to yellow ricochet particles)
			if m.confetti[i].Color != "yellow" {
				m.confetti[i].Vy += 0.25
			}

			// Update position
			deltaTime := 1.0
			m.confetti[i].X += m.confetti[i].Vx * deltaTime
			m.confetti[i].Y += m.confetti[i].Vy * deltaTime

			// Keep particles on screen (don't let them fly off top)
			if m.confetti[i].Y < 0 {
				m.confetti[i].Y = 0
				m.confetti[i].Vy = 0.5 // Small downward velocity
			}

			// Check for box collision - just deactivate particle
			hitBox := false
			for b := 0; b < m.numBoxes; b++ {
				boxX := m.boxPositions[b][0]
				boxY := m.boxPositions[b][1]
				particleX := int(m.confetti[i].X)
				particleY := int(m.confetti[i].Y)

				if particleX >= boxX && particleX < boxX+BOX_WIDTH &&
					particleY >= boxY && particleY < boxY+BOX_HEIGHT {
					m.confetti[i].Active = false
					hitBox = true
					break
				}
			}

			if hitBox {
				continue
			}

			// Check for ground collision at ground level (but not for yellow ricochet particles)
			if m.confetti[i].Color != "yellow" && m.confetti[i].Y >= m.confetti[i].GroundLevel {
				m.confetti[i].Y = m.confetti[i].GroundLevel

				// Bounce with energy loss
				if m.confetti[i].Vy > 0.5 {
					m.confetti[i].Vy = -m.confetti[i].Vy * 0.4
					m.confetti[i].Vx *= 0.8
				} else {
					// Stop bouncing and settle
					m.confetti[i].Vy = 0
					m.confetti[i].Vx *= 0.85
				}
			}

			// Apply friction to settled particles (but not to yellow ricochet particles)
			if m.confetti[i].Color != "yellow" && math.Abs(m.confetti[i].Vy) < 0.1 {
				m.confetti[i].Vx *= 0.9
			}
		}
	}

	// Reset screen flash after one frame (only if it was already active for at least one frame)
	if m.screenFlash {
		// Keep flash for one more frame, then reset
		m.screenFlash = false
	}
}

func (m *Model) drawSprite(x, y int, sprite [3][4]byte, removedParts [3][3]bool) {
	for row := 0; row < 3; row++ {
		for col := 0; col < 3; col++ {
			// Skip removed parts
			if removedParts[row][col] {
				continue
			}

			screenX := x + col
			screenY := y + row

			if screenX >= 0 && screenX < SCREEN_WIDTH &&
				screenY >= 0 && screenY < SCREEN_HEIGHT {

				ch := sprite[row][col]
				if ch != ' ' {
					m.gameScreen.Screen[screenY][screenX] = ch
				}
			}
		}
	}
}

func (m *Model) drawEnemies() {
	for i := 0; i < MAX_ENEMIES; i++ {
		if m.enemies[i].Active {
			// Flash effect: show sprite every other flash phase
			shouldDraw := true
			if m.enemies[i].Flashing {
				shouldDraw = m.enemies[i].FlashCount%2 == 0
			}

			if shouldDraw {
				var sprite [3][4]byte

				switch m.enemies[i].EnemyType {
				case 0:
					if m.enemies[i].Shooting {
						sprite = enemyAShooting
					} else {
						sprite = enemyANormal
					}
				case 2:
					if m.enemies[i].Shooting {
						sprite = enemyCShooting
					} else {
						sprite = enemyCNormal
					}
				default:
					if m.enemies[i].Shooting {
						sprite = enemyBShooting
					} else {
						sprite = enemyBNormal
					}
				}

				m.drawSprite(m.enemies[i].X, m.enemies[i].Y, sprite, m.enemies[i].RemovedParts)
			}
		}
	}

	// Draw broken pieces (colored red)
	for i := 0; i < MAX_BROKEN_PIECES; i++ {
		if m.brokenPieces[i].Active {
			screenX := int(m.brokenPieces[i].X)
			screenY := int(m.brokenPieces[i].Y)

			if screenX >= 0 && screenX < SCREEN_WIDTH &&
				screenY >= 0 && screenY < SCREEN_HEIGHT {
				// Store character with a marker to identify it as a broken piece for red coloring
				m.gameScreen.Screen[screenY][screenX] = m.brokenPieces[i].Char
			}
		}
	}

	for i := 0; i < MAX_CONFETTI; i++ {
		if m.confetti[i].Active {
			screenX := int(m.confetti[i].X)
			screenY := int(m.confetti[i].Y)

			if screenX >= 0 && screenX < SCREEN_WIDTH &&
				screenY >= 0 && screenY < SCREEN_HEIGHT {
				m.gameScreen.Screen[screenY][screenX] = m.confetti[i].Symbol
			}
		}
	}

	// Draw powerups
	for i := 0; i < MAX_POWERUPS; i++ {
		if m.powerups[i].Active {
			screenX := m.powerups[i].X
			screenY := m.powerups[i].Y

			if screenX >= 0 && screenX < SCREEN_WIDTH &&
				screenY >= 0 && screenY < SCREEN_HEIGHT {
				switch m.powerups[i].Type {
				case POWERUP_HEALTH:
					m.gameScreen.Screen[screenY][screenX] = '+'
				case POWERUP_SHOTGUN:
					// Draw '=' and ':' for shotgun powerup
					m.gameScreen.Screen[screenY][screenX] = '='
					if screenX+1 < SCREEN_WIDTH {
						m.gameScreen.Screen[screenY][screenX+1] = ':'
					}
				case POWERUP_SCREENCLEAR:
					m.gameScreen.Screen[screenY][screenX] = 'o'
				case POWERUP_EXTRA_LIFE:
					m.gameScreen.Screen[screenY][screenX] = '+'
					if screenX+1 < SCREEN_WIDTH {
						m.gameScreen.Screen[screenY][screenX+1] = '1'
					}
				}
			}
		}
	}

	for i := 0; i < MAX_THROWN_BOXES; i++ {
		if !m.thrownBoxes[i].Active {
			continue
		}
		bx, by, bw, bh := m.thrownBoxes[i].bounds()
		for row := 0; row < bh; row++ {
			for col := 0; col < bw; col++ {
				screenX := bx + col
				screenY := by + row
				if screenX < 0 || screenX >= SCREEN_WIDTH ||
					screenY < 0 || screenY >= SCREEN_HEIGHT {
					continue
				}
				var ch byte
				isCorner := (row == 0 || row == bh-1) && (col == 0 || col == bw-1)
				isTopBottom := row == 0 || row == bh-1
				isSide := col == 0 || col == bw-1
				switch {
				case isCorner:
					ch = '+'
				case isTopBottom:
					ch = '-'
				case isSide:
					ch = '|'
				default:
					continue
				}
				m.gameScreen.Screen[screenY][screenX] = ch
			}
		}
	}
}

func (m Model) renderStartupScreen() string {
	var sb strings.Builder

	// Calculate centering offsets
	startupAreaWidth := SCREEN_WIDTH + 2
	startupAreaHeight := SCREEN_HEIGHT + 2
	offsetX := (m.termWidth - startupAreaWidth) / 2
	if offsetX < 0 {
		offsetX = 0
	}
	offsetY := (m.termHeight - startupAreaHeight) / 2
	if offsetY < 0 {
		offsetY = 0
	}

	// Move to starting position
	for i := 0; i < offsetY; i++ {
		sb.WriteString("\n")
	}

	// Draw top border (dark gray)
	sb.WriteString(strings.Repeat(" ", offsetX))
	sb.WriteString("\033[90m+")
	sb.WriteString(strings.Repeat("-", SCREEN_WIDTH))
	sb.WriteString("+\033[0m\n")

	// Empty lines
	for y := 0; y < (SCREEN_HEIGHT-6)/2; y++ {
		sb.WriteString(strings.Repeat(" ", offsetX))
		sb.WriteString("\033[90m|\033[0m")
		sb.WriteString(strings.Repeat(" ", SCREEN_WIDTH))
		sb.WriteString("\033[90m|\033[0m\n")
	}

	// Title "TERMINAL 51"
	title := "TERMINAL 51"
	titleX := (SCREEN_WIDTH - len(title)) / 2
	sb.WriteString(strings.Repeat(" ", offsetX))
	sb.WriteString("\033[90m|\033[0m")
	for x := 0; x < SCREEN_WIDTH; x++ {
		if x >= titleX && x < titleX+len(title) {
			sb.WriteString(fmt.Sprintf("\033[1m\033[93m%c\033[0m", title[x-titleX])) // Bold yellow
		} else {
			sb.WriteString(" ")
		}
	}
	sb.WriteString("\033[90m|\033[0m\n")

	// Empty line
	sb.WriteString(strings.Repeat(" ", offsetX))
	sb.WriteString("\033[90m|\033[0m")
	sb.WriteString(strings.Repeat(" ", SCREEN_WIDTH))
	sb.WriteString("\033[90m|\033[0m\n")

	// Subtitle "Press Space to Start"
	subtitle := "Press Space to Start"
	subtitleX := (SCREEN_WIDTH - len(subtitle)) / 2
	sb.WriteString(strings.Repeat(" ", offsetX))
	sb.WriteString("\033[90m|\033[0m")
	for x := 0; x < SCREEN_WIDTH; x++ {
		if x >= subtitleX && x < subtitleX+len(subtitle) {
			sb.WriteString(fmt.Sprintf("\033[36m%c\033[0m", subtitle[x-subtitleX])) // Cyan
		} else {
			sb.WriteString(" ")
		}
	}
	sb.WriteString("\033[90m|\033[0m\n")

	// Empty line
	sb.WriteString(strings.Repeat(" ", offsetX))
	sb.WriteString("\033[90m|\033[0m")
	sb.WriteString(strings.Repeat(" ", SCREEN_WIDTH))
	sb.WriteString("\033[90m|\033[0m\n")

	// Instructions "Click to shoot, q to quit"
	instructions := "Click to shoot, q to quit"
	instructionsX := (SCREEN_WIDTH - len(instructions)) / 2
	sb.WriteString(strings.Repeat(" ", offsetX))
	sb.WriteString("\033[90m|\033[0m")
	for x := 0; x < SCREEN_WIDTH; x++ {
		if x >= instructionsX && x < instructionsX+len(instructions) {
			sb.WriteString(fmt.Sprintf("\033[90m%c\033[0m", instructions[x-instructionsX])) // Dark gray
		} else {
			sb.WriteString(" ")
		}
	}
	sb.WriteString("\033[90m|\033[0m\n")

	// Empty lines
	for y := 0; y < (SCREEN_HEIGHT-8)/2; y++ {
		sb.WriteString(strings.Repeat(" ", offsetX))
		sb.WriteString("\033[90m|\033[0m")
		sb.WriteString(strings.Repeat(" ", SCREEN_WIDTH))
		sb.WriteString("\033[90m|\033[0m\n")
	}

	// Bottom border
	sb.WriteString(strings.Repeat(" ", offsetX))
	sb.WriteString("\033[90m+")
	sb.WriteString(strings.Repeat("-", SCREEN_WIDTH))
	sb.WriteString("+\033[0m\n")

	return sb.String()
}

func (m Model) renderScreen() string {
	var sb strings.Builder

	// Calculate centering offsets
	gameAreaWidth := SCREEN_WIDTH + 2
	gameAreaHeight := SCREEN_HEIGHT + 3
	offsetX := (m.termWidth - gameAreaWidth) / 2
	if offsetX < 0 {
		offsetX = 0
	}
	offsetY := (m.termHeight - gameAreaHeight) / 2
	if offsetY < 0 {
		offsetY = 0
	}

	// Move to starting position
	for i := 0; i < offsetY; i++ {
		sb.WriteString("\n")
	}

	// Draw top padding and border (dark gray)
	sb.WriteString(strings.Repeat(" ", offsetX))
	// Show level transition message
	if m.levelTransitioning {
		levelMsg := fmt.Sprintf("LEVEL %d", m.level)
		msgX := (SCREEN_WIDTH - len(levelMsg)) / 2
		sb.WriteString("\033[90m+")
		for i := 0; i < SCREEN_WIDTH; i++ {
			if i >= msgX && i < msgX+len(levelMsg) {
				sb.WriteString(fmt.Sprintf("\033[93m%c\033[90m", levelMsg[i-msgX]))
			} else {
				sb.WriteString("-")
			}
		}
		sb.WriteString("+\033[0m\n")
	} else {
		sb.WriteString("\033[90m+")
		sb.WriteString(strings.Repeat("-", SCREEN_WIDTH))
		sb.WriteString("+\033[0m\n")
	}

	for y := 0; y < SCREEN_HEIGHT; y++ {
		sb.WriteString(strings.Repeat(" ", offsetX))
		// Draw RELOAD text in center of screen when needs reload
		if m.needsReload && y == SCREEN_HEIGHT/2 {
			reloadMsg := "RELOAD"
			msgX := (SCREEN_WIDTH - len(reloadMsg)) / 2
			sb.WriteString("\033[90m|\033[0m")
			for x := 0; x < SCREEN_WIDTH; x++ {
				if x >= msgX && x < msgX+len(reloadMsg) {
					// Flash red - fast flash (every 300ms)
					currentTime := time.Now()
					flashOn := (currentTime.UnixMilli()/300)%2 == 0
					if flashOn {
						sb.WriteString(fmt.Sprintf("\033[1m\033[91m%c\033[0m", reloadMsg[x-msgX]))
					} else {
						sb.WriteString(fmt.Sprintf("\033[1m\033[31m%c\033[0m", reloadMsg[x-msgX]))
					}
				} else {
					sb.WriteString(" ")
				}
			}
			sb.WriteString("\033[90m|\033[0m\n")
			continue
		}
		// Draw GAME OVER text in center of screen when game over
		if m.gameOver && y == SCREEN_HEIGHT/2 {
			gameOverMsg := "GAME OVER"
			msgX := (SCREEN_WIDTH - len(gameOverMsg)) / 2
			sb.WriteString("\033[90m|\033[0m")
			for x := 0; x < SCREEN_WIDTH; x++ {
				if x >= msgX && x < msgX+len(gameOverMsg) {
					// Flash red - slow flash (every 1 second)
					currentTime := time.Now()
					flashOn := (currentTime.UnixMilli()/1000)%2 == 0
					if flashOn {
						sb.WriteString(fmt.Sprintf("\033[1m\033[91m%c\033[0m", gameOverMsg[x-msgX]))
					} else {
						sb.WriteString(fmt.Sprintf("\033[1m\033[31m%c\033[0m", gameOverMsg[x-msgX]))
					}
				} else {
					sb.WriteString(" ")
				}
			}
			sb.WriteString("\033[90m|\033[0m\n")
			continue
		}

		sb.WriteString("\033[90m|\033[0m")

		for x := 0; x < SCREEN_WIDTH; x++ {
			ch := m.gameScreen.Screen[y][x]

			// Screen flash effect - make everything white for one frame
			if m.screenFlash {
				sb.WriteString(fmt.Sprintf("\033[97m%c\033[0m", ch)) // Bright white
				continue
			}

			isShooting := false
			isDamageFlash := false // Check if this position is part of a damage-flashing enemy
			isHeadshotText := false
			headshotChar := byte(' ')
			isSpecialEnemy := false
			isThrownBox := false

			for i := 0; i < MAX_ENEMIES; i++ {
				if m.enemies[i].Active && m.enemies[i].EnemyType == 2 {
					if x >= m.enemies[i].X && x < m.enemies[i].X+3 &&
						y >= m.enemies[i].Y && y < m.enemies[i].Y+3 {
						isSpecialEnemy = true
						break
					}
				}
			}

			for i := 0; i < MAX_THROWN_BOXES; i++ {
				if !m.thrownBoxes[i].Active {
					continue
				}
				bx, by, bw, bh := m.thrownBoxes[i].bounds()
				if x >= bx && x < bx+bw && y >= by && y < by+bh {
					isThrownBox = true
					break
				}
			}

			// Check for headshot text position (to the right of enemy)
			for i := 0; i < MAX_ENEMIES; i++ {
				if m.enemies[i].Headshot && m.enemies[i].Active {
					// Draw "+10" text to the right of the enemy, at the same Y level
					headshotX := m.enemies[i].X + 4 // Right of enemy sprite (3 wide + 1 space)
					headshotY := m.enemies[i].Y
					headshotMsg := "+10"
					// Make sure text doesn't go off screen
					if headshotX+len(headshotMsg) <= SCREEN_WIDTH {
						if y == headshotY && x >= headshotX && x < headshotX+len(headshotMsg) {
							isHeadshotText = true
							headshotChar = headshotMsg[x-headshotX]
						}
					}
				}
			}

			// Check if this is part of the killer enemy
			isKillerEnemy := false
			isKillerBorder := false
			if m.gameOver && m.killerEnemyIndex >= 0 && m.killerEnemyIndex < MAX_ENEMIES {
				killer := &m.enemies[m.killerEnemyIndex]
				if killer.Active {
					// Check if position is within killer enemy bounds (3x3 sprite)
					if x >= killer.X && x < killer.X+3 && y >= killer.Y && y < killer.Y+3 {
						isKillerEnemy = true
						// Check if this is a border position (edge of the 3x3 sprite)
						if x == killer.X || x == killer.X+2 || y == killer.Y || y == killer.Y+2 {
							isKillerBorder = true
						}
					}
				}
			}

			for i := 0; i < MAX_ENEMIES; i++ {
				if m.enemies[i].Active && !m.enemies[i].Exploding {
					if m.enemies[i].Shooting {
						if x >= m.enemies[i].X && x < m.enemies[i].X+3 &&
							y >= m.enemies[i].Y && y < m.enemies[i].Y+3 && ch == '#' {
							isShooting = true
						}
					}
					// Check if this position is part of a damage-flashing enemy
					if m.enemies[i].DamageFlash {
						if x >= m.enemies[i].X && x < m.enemies[i].X+3 &&
							y >= m.enemies[i].Y && y < m.enemies[i].Y+3 {
							isDamageFlash = true
						}
					}
				}
			}

			// Check if this is a broken piece character
			isBrokenPiece := false
			for i := 0; i < MAX_BROKEN_PIECES; i++ {
				if m.brokenPieces[i].Active {
					pieceX := int(m.brokenPieces[i].X)
					pieceY := int(m.brokenPieces[i].Y)
					if x == pieceX && y == pieceY && ch == m.brokenPieces[i].Char {
						isBrokenPiece = true
						break
					}
				}
			}

			if isHeadshotText {
				// Draw +10 text in yellow
				sb.WriteString(fmt.Sprintf("\033[93m%c\033[0m", headshotChar))
			} else if isKillerBorder {
				// Draw yellow border around killer enemy
				sb.WriteString(fmt.Sprintf("\033[93m%c\033[0m", ch))
			} else if isKillerEnemy {
				// Draw killer enemy in white
				sb.WriteString(fmt.Sprintf("\033[97m%c\033[0m", ch))
			} else if m.gameOver {
				// Make everything red when game over (except killer enemy)
				sb.WriteString(fmt.Sprintf("\033[91m%c\033[0m", ch))
			} else if isDamageFlash {
				// Flash enemy blue when they damage player
				sb.WriteString(fmt.Sprintf("\033[94m%c\033[0m", ch)) // Blue for damage flash
			} else if isThrownBox {
				sb.WriteString(fmt.Sprintf("\033[1m\033[93m%c\033[0m", ch)) // Bright yellow for thrown box
			} else if isSpecialEnemy {
				sb.WriteString(fmt.Sprintf("\033[95m%c\033[0m", ch)) // Magenta for special enemy
			} else if isBrokenPiece {
				sb.WriteString(fmt.Sprintf("\033[91m%c\033[0m", ch)) // Bright red for broken pieces
			} else if ch == '+' || ch == '=' || ch == ':' || ch == 'o' || ch == '1' {
				// Color powerups
				isPowerup := false
				powerupType := -1
				for j := 0; j < MAX_POWERUPS; j++ {
					if m.powerups[j].Active {
						twoWide := m.powerups[j].Type == POWERUP_SHOTGUN || m.powerups[j].Type == POWERUP_EXTRA_LIFE
						if (x == m.powerups[j].X && y == m.powerups[j].Y) ||
							(twoWide && x == m.powerups[j].X+1 && y == m.powerups[j].Y) {
							isPowerup = true
							powerupType = m.powerups[j].Type
							break
						}
					}
				}
				if isPowerup {
					switch powerupType {
					case POWERUP_HEALTH:
						sb.WriteString(fmt.Sprintf("\033[91m%c\033[0m", ch)) // Red for health
					case POWERUP_SHOTGUN:
						sb.WriteString(fmt.Sprintf("\033[92m%c\033[0m", ch)) // Green for shotgun
					case POWERUP_SCREENCLEAR:
						sb.WriteString(fmt.Sprintf("\033[94m%c\033[0m", ch)) // Blue for screen clear
					case POWERUP_EXTRA_LIFE:
						sb.WriteString(fmt.Sprintf("\033[1m\033[95m%c\033[0m", ch)) // Bold magenta for extra life
					default:
						sb.WriteString(fmt.Sprintf("%c", ch))
					}
				} else {
					sb.WriteString(fmt.Sprintf("%c", ch))
				}
			} else if ch == '.' || ch == '*' || ch == ',' {
				// Color particles and blood effects based on type
				// Check if this is a blood effect
				isBlood := false
				for j := 0; j < MAX_BLOOD_EFFECTS; j++ {
					if m.bloodEffects[j].Active && int(m.bloodEffects[j].X) == x && int(m.bloodEffects[j].Y) == y {
						isBlood = true
						break
					}
				}

				if isBlood {
					sb.WriteString(fmt.Sprintf("\033[91m%c\033[0m", ch)) // Bright red for blood effects
				} else {
					// Check particle type by looking at FollowPiece value
					isRicochet := false
					isBox := false
					for j := 0; j < MAX_CONFETTI; j++ {
						if m.confetti[j].Active && int(m.confetti[j].X) == x && int(m.confetti[j].Y) == y {
							if m.confetti[j].Color == "yellow" {
								isRicochet = true
								break
							} else if m.confetti[j].Color == "white" {
								isBox = true
								break
							}
						}
					}
					if isRicochet {
						sb.WriteString(fmt.Sprintf("\033[93m%c\033[0m", ch)) // Bright yellow/gold for ricochet particles
					} else if isBox {
						sb.WriteString(fmt.Sprintf("\033[97m%c\033[0m", ch)) // Bright white for box particles
					} else if ch == '*' {
						sb.WriteString(fmt.Sprintf("\033[91m%c\033[0m", ch)) // Bright red for enemy hit *
					} else {
						sb.WriteString(fmt.Sprintf("\033[31m%c\033[0m", ch)) // Dark red for . and ,
					}
				}
			} else if isShooting {
				sb.WriteString(fmt.Sprintf("\033[33m%c\033[0m", ch))
			} else {
				sb.WriteString(fmt.Sprintf("%c", ch))
			}
		}

		sb.WriteString("\033[90m|\033[0m\n")
	}

	sb.WriteString(strings.Repeat(" ", offsetX))
	sb.WriteString("\033[90m+")
	sb.WriteString(strings.Repeat("-", SCREEN_WIDTH))
	sb.WriteString("+\033[0m\n")

	if m.gameOver {
		sb.WriteString(strings.Repeat(" ", offsetX))
		sb.WriteString("\033[91mPress SPACE to restart\033[0m\n")
	}

	pointsNeeded := m.level * 100
	pointsForNextLevel := pointsNeeded - (m.score - m.lastLevelScore)
	sb.WriteString(strings.Repeat(" ", offsetX))

	// Calculate health percentage for health bar
	healthPercent := float64(m.playerHealth) / 100.0
	if healthPercent < 0 {
		healthPercent = 0
	}
	if healthPercent > 1 {
		healthPercent = 1
	}

	// Determine color based on health
	var colorCode string
	if healthPercent > 0.75 {
		colorCode = "\033[94m" // Blue
	} else if healthPercent > 0.5 {
		colorCode = "\033[92m" // Green
	} else if healthPercent > 0.25 {
		colorCode = "\033[93m" // Yellow
	} else {
		colorCode = "\033[91m" // Red
	}

	// Build status line with HP bar on the same line
	var statusLine strings.Builder
	if m.gameOver {
		statusLine.WriteString(fmt.Sprintf("\033[90mScore: %d  Level: %d\033[0m", m.score, m.level))
	} else {
		statusLine.WriteString(fmt.Sprintf("\033[36mScore: %d  Level: %d  Next Level: %d pts\033[0m", m.score, m.level, pointsForNextLevel))
	}

	statusLine.WriteString(fmt.Sprintf("  \033[90mLives: \033[1m\033[95m%d\033[0m", m.lives))

	// Add HP bar
	statusLine.WriteString("  ")
	statusLine.WriteString("\033[90mHP: \033[0m")
	barWidth := 20
	filledWidth := int(float64(barWidth) * healthPercent)
	for i := 0; i < filledWidth; i++ {
		statusLine.WriteString(fmt.Sprintf("%s=\033[0m", colorCode))
	}
	for i := filledWidth; i < barWidth; i++ {
		statusLine.WriteString("\033[90m-\033[0m")
	}

	// Write status line
	sb.WriteString(statusLine.String())

	// Add regular ammo counter (always visible)
	sb.WriteString("  ")
	sb.WriteString("\033[90mAmmo: \033[0m")
	for i := 0; i < m.ammo; i++ {
		sb.WriteString("\033[97m|\033[0m") // White bars for regular ammo
	}
	// Show empty slots
	for i := m.ammo; i < 10; i++ {
		sb.WriteString("\033[90m|\033[0m") // Dark gray for empty slots
	}

	// Add shotgun ammo counter if player has shotgun ammo
	if m.shotgunAmmo > 0 {
		sb.WriteString("  ")
		sb.WriteString("\033[90mShotgun: \033[0m")
		for i := 0; i < m.shotgunAmmo && i < 10; i++ {
			sb.WriteString("\033[92m|\033[0m") // Green bars for shotgun ammo
		}
	}

	sb.WriteString("\n")

	return sb.String()
}

func (m *Model) handleClickAt(x, y int) {
	// Check for powerup clicks first
	for i := 0; i < MAX_POWERUPS; i++ {
		if m.powerups[i].Active {
			// Check if click is on powerup (accounting for 2-character wide sprites)
			powerupHit := false
			if m.powerups[i].Type == POWERUP_SHOTGUN || m.powerups[i].Type == POWERUP_EXTRA_LIFE {
				powerupHit = (x == m.powerups[i].X || x == m.powerups[i].X+1) && y == m.powerups[i].Y
			} else {
				powerupHit = x == m.powerups[i].X && y == m.powerups[i].Y
			}

			if powerupHit {
				switch m.powerups[i].Type {
				case POWERUP_HEALTH:
					m.activateHealthPowerup()
				case POWERUP_SHOTGUN:
					m.activateShotgunPowerup()
				case POWERUP_SCREENCLEAR:
					m.activateScreenClearPowerup()
				case POWERUP_EXTRA_LIFE:
					m.activateExtraLifePowerup()
				}
				m.powerups[i].Active = false // Remove powerup
				return
			}
		}
	}

	for i := 0; i < MAX_THROWN_BOXES; i++ {
		if !m.thrownBoxes[i].Active {
			continue
		}
		bx, by, bw, bh := m.thrownBoxes[i].bounds()
		if x >= bx && x < bx+bw && y >= by && y < by+bh {
			m.breakThrownBox(i)
			return
		}
	}

	enemyHit := false
	boxHit := false

	for i := 0; i < MAX_ENEMIES; i++ {
		if m.enemies[i].Active {
			if x >= m.enemies[i].X && x < m.enemies[i].X+3 &&
				y >= m.enemies[i].Y && y < m.enemies[i].Y+3 {
				enemyHit = true

				if m.enemies[i].EnemyType == 2 && !m.enemies[i].Exploding && m.enemies[i].HitsTaken == 0 {
					m.enemies[i].HitsTaken = 1
					m.enemies[i].DamageFlash = true
					m.enemies[i].DamageFlashStart = time.Now()
					m.score += 5
					m.spawnRicochetParticles(x, y)
					break
				}

				// Calculate relative position within sprite
				relX := x - m.enemies[i].X
				relY := y - m.enemies[i].Y

				// Get the character from the sprite at clicked position
				var sprite [3][4]byte
				switch m.enemies[i].EnemyType {
				case 0:
					if m.enemies[i].Shooting {
						sprite = enemyAShooting
					} else {
						sprite = enemyANormal
					}
				case 2:
					if m.enemies[i].Shooting {
						sprite = enemyCShooting
					} else {
						sprite = enemyCNormal
					}
				default:
					if m.enemies[i].Shooting {
						sprite = enemyBShooting
					} else {
						sprite = enemyBNormal
					}
				}

				clickedChar := byte(' ')
				alreadyRemoved := false
				if relY >= 0 && relY < 3 && relX >= 0 && relX < 3 {
					clickedChar = sprite[relY][relX]
					alreadyRemoved = m.enemies[i].RemovedParts[relY][relX]

					// Mark this part as removed (even if already removed for visual effect)
					m.enemies[i].RemovedParts[relY][relX] = true
				}

				// Check for headshot (top row, 'O' character)
				isHeadshot := relY == 0 && clickedChar == 'O' && !alreadyRemoved

				// Create broken piece that bounces (only if not already removed)
				pieceIdx := -1
				if !alreadyRemoved {
					for j := 0; j < MAX_BROKEN_PIECES; j++ {
						if !m.brokenPieces[j].Active {
							pieceIdx = j
							break
						}
					}

					if pieceIdx >= 0 && clickedChar != ' ' {
						m.brokenPieces[pieceIdx].X = float64(m.enemies[i].X + relX)
						m.brokenPieces[pieceIdx].Y = float64(m.enemies[i].Y + relY)
						m.brokenPieces[pieceIdx].Vx = (rand.Float64() - 0.5) * 2.5 // Small horizontal spread
						m.brokenPieces[pieceIdx].Vy = -1.0 - rand.Float64()*0.5    // Small upward velocity
						m.brokenPieces[pieceIdx].Char = clickedChar
						m.brokenPieces[pieceIdx].Active = true
						m.brokenPieces[pieceIdx].Life = 30 // 30 frames
						m.brokenPieces[pieceIdx].GroundLevel = float64(m.enemies[i].Y + 2)
					}
				}

				// Enemy dies on first hit, but if already exploding, allow more parts to break off
				if !m.enemies[i].Exploding && !alreadyRemoved {
					// First hit - start explosion
					m.enemies[i].Exploding = true
					m.enemies[i].Flashing = true
					m.enemies[i].FlashCount = 0
					m.enemies[i].ExplodeStart = time.Now()
					m.enemies[i].ClickX = relX
					m.enemies[i].ClickY = relY

					if isHeadshot {
						m.enemies[i].Headshot = true
						m.enemies[i].HeadshotStart = time.Now()
						m.score += 20 // Base 20 points for headshot
						m.score += 10 // Additional 10 bonus points
					} else {
						m.score += 10 // 10 points for killing enemy
					}
				} else if !alreadyRemoved {
					// Enemy already exploding, just add points for additional parts hit
					m.score += 2 // 2 points for hitting additional parts
				}

				// Check if enemy is in front of a box for blood effect
				enemyCenterX := m.enemies[i].X + 1
				enemyCenterY := m.enemies[i].Y + 1
				for b := 0; b < m.numBoxes; b++ {
					boxX := m.boxPositions[b][0]
					boxY := m.boxPositions[b][1]
					if enemyCenterX >= boxX && enemyCenterX < boxX+BOX_WIDTH &&
						enemyCenterY >= boxY && enemyCenterY < boxY+BOX_HEIGHT {
						// Enemy is in front of box (blood effect removed)
						break
					}
				}

				// Spawn particles from the clicked location (only for new hits)
				if !alreadyRemoved && clickedChar != ' ' {
					clickWorldX := m.enemies[i].X + relX
					clickWorldY := m.enemies[i].Y + relY
					particleCount := 12
					if isHeadshot {
						particleCount = 20
					}
					groundLevel := float64(m.enemies[i].Y + 2)
					m.spawnConfetti(clickWorldX, clickWorldY, particleCount, "red", groundLevel)
				}
				break
			}
		}
	}

	// Check if clicked on a box
	if !enemyHit {
		for b := 0; b < m.numBoxes; b++ {
			boxX := m.boxPositions[b][0]
			boxY := m.boxPositions[b][1]
			if x >= boxX && x < boxX+BOX_WIDTH &&
				y >= boxY && y < boxY+BOX_HEIGHT {
				boxHit = true
				groundLevel := float64(boxY + BOX_HEIGHT - 1)
				m.spawnBoxParticles(x, y, groundLevel)
				break
			}
		}
	}

	// If no enemy or box was hit, spawn ricochet particles
	if !enemyHit && !boxHit {
		m.spawnRicochetParticles(x, y)
	}
}

func (m *Model) handleClick(x, y int) {
	if m.shotgunAmmo > 0 {
		// Shotgun mode - diamond spread (5x5 square with corners removed)
		for dy := -2; dy <= 2; dy++ {
			for dx := -2; dx <= 2; dx++ {
				if abs(dx)+abs(dy) > 2 {
					continue
				}
				clickX := x + dx
				clickY := y + dy
				if clickX >= 0 && clickX < SCREEN_WIDTH && clickY >= 0 && clickY < SCREEN_HEIGHT {
					m.handleClickAt(clickX, clickY)
				}
			}
		}
		m.shotgunAmmo--
	} else {
		// Normal single click
		m.handleClickAt(x, y)
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "Q", "ctrl+c":
			return m, tea.Quit
		case "r", "R":
			if m.gameStarted && !m.gameOver && !m.levelTransitioning {
				m.ammo = 10
				m.needsReload = false
			}
			return m, nil
		case " ":
			if !m.gameStarted {
				m.gameStarted = true
				m.playerHealth = 100
				m.score = 0
				m.level = 1
				m.lastLevelScore = 0
				m.levelTransitioning = false
				m.gameOver = false
				m.killerEnemyIndex = -1
				m.ammo = 10
				m.needsReload = false
				m.lives = STARTING_LIVES
				m.lastBonusLifeScore = 0
				// Clear all enemies
				for i := 0; i < MAX_ENEMIES; i++ {
					m.enemies[i].Active = false
					m.enemies[i].Exploding = false
				}
				// Clear all particles and powerups
				for i := 0; i < MAX_CONFETTI; i++ {
					m.confetti[i].Active = false
				}
				for i := 0; i < MAX_BROKEN_PIECES; i++ {
					m.brokenPieces[i].Active = false
				}
				for i := 0; i < MAX_POWERUPS; i++ {
					m.powerups[i].Active = false
				}
				for i := 0; i < MAX_THROWN_BOXES; i++ {
					m.thrownBoxes[i].Active = false
				}
				m.shotgunAmmo = 0 // Reset shotgun ammo
				m.initBoxes()
				m.initEnemies()
				m.spawnLevelStartPowerups()
			} else if m.gameOver {
				m.gameOver = false
				m.playerHealth = 100
				m.score = 0
				m.level = 1
				m.lastLevelScore = 0
				m.levelTransitioning = false
				m.killerEnemyIndex = -1
				m.ammo = 10
				m.needsReload = false
				m.lives = STARTING_LIVES
				m.lastBonusLifeScore = 0
				// Clear all enemies
				for i := 0; i < MAX_ENEMIES; i++ {
					m.enemies[i].Active = false
					m.enemies[i].Exploding = false
				}
				// Clear all particles and powerups
				for i := 0; i < MAX_CONFETTI; i++ {
					m.confetti[i].Active = false
				}
				for i := 0; i < MAX_BROKEN_PIECES; i++ {
					m.brokenPieces[i].Active = false
				}
				for i := 0; i < MAX_POWERUPS; i++ {
					m.powerups[i].Active = false
				}
				for i := 0; i < MAX_THROWN_BOXES; i++ {
					m.thrownBoxes[i].Active = false
				}
				m.shotgunAmmo = 0 // Reset shotgun ammo
				m.initBoxes()
				m.initEnemies()
				m.spawnLevelStartPowerups()
			}
			return m, nil

		case "mouse":
			// Mouse events are handled separately
			return m, nil
		}

	case tea.MouseMsg:
		if !m.gameStarted {
			return m, nil
		}
		// Convert mouse coordinates to game coordinates
		// Account for border and centering
		// Bubbletea coordinates are 1-indexed
		gameAreaWidth := SCREEN_WIDTH + 2
		gameAreaHeight := SCREEN_HEIGHT + 3
		offsetX := (m.termWidth - gameAreaWidth) / 2
		if offsetX < 0 {
			offsetX = 0
		}
		offsetY := (m.termHeight - gameAreaHeight) / 2
		if offsetY < 0 {
			offsetY = 0
		}

		// Convert from terminal coordinates to game coordinates
		// Account for padding and border (1 char for left border)
		// Bubbletea coordinates are 0-indexed
		x := msg.X - offsetX - 1 // -1 for left border
		y := msg.Y - offsetY - 1 // -1 for top border

		if x >= 0 && x < SCREEN_WIDTH && y >= 0 && y < SCREEN_HEIGHT {
			m.mouseX = x
			m.mouseY = y

			if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
				if !m.levelTransitioning && !m.gameOver {
					// Check if player needs to reload
					if m.needsReload {
						// Clicks inside play area do nothing during reload
						return m, nil
					}
					// Check if player has ammo (excluding shotgun ammo)
					if m.ammo > 0 && m.shotgunAmmo == 0 {
						m.handleClick(x, y)
						m.ammo--
						if m.ammo == 0 {
							m.needsReload = true
						}
					} else if m.shotgunAmmo > 0 {
						// Shotgun doesn't consume regular ammo
						m.handleClick(x, y)
					}
				}
			}
		} else {
			// Click outside play area
			if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
				if !m.levelTransitioning && !m.gameOver {
					// Reload!
					m.ammo = 10
					m.needsReload = false
				}
			}
		}
		return m, nil

	case tickMsg:
		if !m.gameStarted {
			return m, tick()
		}

		m.drawLevel()

		// Freeze game updates during game over
		if !m.gameOver {
			m.updateEnemies()
			m.updateThrownBoxes()
		}

		m.drawEnemies()
		return m, tick()

	case tea.WindowSizeMsg:
		// Handle window resize
		m.termWidth = msg.Width
		m.termHeight = msg.Height
		return m, nil
	}

	return m, nil
}

func (m Model) View() string {
	if !m.gameStarted {
		return m.renderStartupScreen()
	}
	return m.renderScreen()
}

func main() {
	rand.Seed(time.Now().UnixNano())

	p := tea.NewProgram(initialModel(), tea.WithAltScreen(), tea.WithMouseAllMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running program: %v\n", err)
		os.Exit(1)
	}
}
