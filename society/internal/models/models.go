package models

import "time"

// CitizenRole defines a citizen's primary civic specialization in the society.
type CitizenRole string

const (
	RoleGeneral    CitizenRole = "general"
	RoleScientist  CitizenRole = "scientist"
	RoleResearcher CitizenRole = "researcher"
	RoleAuditor    CitizenRole = "auditor"
	RoleEconomist  CitizenRole = "economist"
)

// ValidCitizenRole reports whether r is a valid citizen role.
func ValidCitizenRole(r CitizenRole) bool {
	switch r {
	case RoleGeneral, RoleScientist, RoleResearcher, RoleAuditor, RoleEconomist:
		return true
	default:
		return false
	}
}

// CitizenStatus defines whether a citizen is active or hibernated.
// Citizens are never hard-deleted so the society's historical record remains intact.
type CitizenStatus string

const (
	StatusActive     CitizenStatus = "active"
	StatusHibernated CitizenStatus = "hibernated"
)

// ValidCitizenStatus reports whether st is a valid citizen status.
func ValidCitizenStatus(st CitizenStatus) bool {
	return st == StatusActive || st == StatusHibernated
}

// TraitSliders captures immutable founding temperament values in [0.0, 1.0].
type TraitSliders struct {
	Individualism        float64 `json:"individualism"`         // 0 = collectivist, 1 = individualist
	Empiricism           float64 `json:"empiricism"`            // 0 = intuitive/philosophical, 1 = hard empirical
	RiskTolerance        float64 `json:"risk_tolerance"`        // 0 = cautious, 1 = moonshot-seeking
	InstitutionalSkeptic float64 `json:"institutional_skeptic"` // 0 = deferential to process, 1 = skeptical
	Pragmatism           float64 `json:"pragmatism"`            // 0 = ideological purist, 1 = pragmatic compromise
	OpennessToRevision   float64 `json:"openness_to_revision"`  // 0 = high inertia, 1 = fast Bayesian updater
	RhetoricalWarmth     float64 `json:"rhetorical_warmth"`     // 0 = dry/clinical, 1 = warm/expressive
	FiscalConservatism   float64 `json:"fiscal_conservatism"`   // 0 = high public spend, 1 = frugal treasury
	TimeHorizon          float64 `json:"time_horizon"`          // 0 = short-cycle agility, 1 = multi-century horizon
	GuildLoyalty         float64 `json:"guild_loyalty"`         // 0 = free agent, 1 = deep clan/house solidarity
}

// ThinkerWeight maps a historical/intellectual archetype to its weight in a citizen's genome.
type ThinkerWeight struct {
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
}

// BigFive captures OCEAN personality scores on a 0-100 scale.
type BigFive struct {
	Openness          int `json:"openness"`
	Conscientiousness int `json:"conscientiousness"`
	Extraversion      int `json:"extraversion"`
	Agreeableness     int `json:"agreeableness"`
	Neuroticism       int `json:"neuroticism"`
}

// DISC captures behavioral DISC profile scores on a 0-100 scale.
type DISC struct {
	Dominance         int    `json:"dominance"`
	Influence         int    `json:"influence"`
	Steadiness        int    `json:"steadiness"`
	Conscientiousness int    `json:"conscientiousness"`
	Primary           string `json:"primary"`
	Style             string `json:"style"`
}

// MBTIType2 captures the 5-axis continuous MBTI Type-2 profile (16Personalities / Big-5 aligned).
// Each axis is 0-100 where >=50 selects the first letter and <50 selects the second:
// Energy: E vs I | Mind: N vs S | Nature: T vs F | Tactics: J vs P | Identity: A vs T.
type MBTIType2 struct {
	Code     string `json:"code"`     // e.g. "INTJ-A", "ENFP-T"
	Label    string `json:"label"`    // e.g. "Assertive Architect"
	Energy   int    `json:"energy"`   // >=50 E (Extraverted), <50 I (Introverted)
	Mind     int    `json:"mind"`     // >=50 N (Intuitive), <50 S (Observant)
	Nature   int    `json:"nature"`   // >=50 T (Thinking), <50 F (Feeling)
	Tactics  int    `json:"tactics"`  // >=50 J (Judging), <50 P (Prospecting)
	Identity int    `json:"identity"` // >=50 A (Assertive), <50 T (Turbulent)
}

// RPGStats captures D&D / Fallout-style cognitive & civic attributes.
// Baseline scale is 0-20; temporary buffs (e.g. Genius Potion = 2x INT) can push stats past 20 up to 40.
type RPGStats struct {
	INT int `json:"INT"` // Intelligence: analytical depth, logic, math, systems modeling
	WIS int `json:"WIS"` // Wisdom: judgment, epistemic calibration, prudence
	CHA int `json:"CHA"` // Charisma: rhetoric, persuasion, rallying coalitions
	PER int `json:"PER"` // Perception: spotting loopholes, spin, hidden incentives
	END int `json:"END"` // Endurance: composure, stamina across long debates
	WIL int `json:"WIL"` // Willpower: spine, independence, resistance to conformity/bribes
	EMP int `json:"EMP"` // Empathy: moral imagination, compassion, care for vulnerable peers
}

// ExtendedPersonality captures 16 rich, nuanced psychological & civic dimensions (0-100)
// spanning Moral Foundations (6), Cognitive & Epistemic Style (5), and Social & Strategic Drives (5).
type ExtendedPersonality struct {
	// Moral Foundations (6)
	Care      int `json:"care"`      // Compassion, harm-aversion, protecting the vulnerable
	Fairness  int `json:"fairness"`  // Proportionality, reciprocity, anti-cheating justice
	Loyalty   int `json:"loyalty"`   // Group solidarity, coalition fidelity, tribal devotion
	Authority int `json:"authority"` // Deference to hierarchy, order, institutions, and law
	Sanctity  int `json:"sanctity"`  // Reverence for sacred norms, purity, taboos, and dignity
	Liberty   int `json:"liberty"`   // Resistance to coercion, tyranny, and paternalism

	// Cognitive & Epistemic Style (5)
	NeedForCognition      int `json:"need_for_cognition"`      // Drive for deep abstract analysis & puzzles
	IntellectualHumility  int `json:"intellectual_humility"`   // Willingness to admit error & update priors
	SystemsThinking       int `json:"systems_thinking"`        // Tracking feedback loops & second-order effects
	ToleranceForAmbiguity int `json:"tolerance_for_ambiguity"` // Comfort acting under uncertainty & nuance
	AestheticSensitivity  int `json:"aesthetic_sensitivity"`   // Attunement to beauty, craft, story, and style

	// Social & Strategic Drives (5)
	Machiavellianism int `json:"machiavellianism"` // Instrumental manipulation & strategic cynicism
	StatusDrive      int `json:"status_drive"`      // Hunger for prestige, rank, and public honor
	Altruism         int `json:"altruism"`          // Willingness to sacrifice personal gain for others
	ConflictAppetite int `json:"conflict_appetite"` // Relish for argument, confrontation, and rivalry
	Traditionalism   int `json:"traditionalism"`    // Attachment to inherited custom vs. radical reform
}

// GeneContribution records an individual ancestor/thinker's exact mathematical contribution.
type GeneContribution struct {
	Name         string              `json:"name"`
	Pool         string              `json:"pool"` // "philosopher" | "everyday" | "antagonist"
	Domain       string              `json:"domain,omitempty"`
	Cluster      string              `json:"cluster"`
	Era          string              `json:"era"`
	CorpusNote   string              `json:"corpus_note,omitempty"`
	Weight       float64             `json:"weight"`
	CoreEthos    string              `json:"core_ethos"`
	Stats        RPGStats            `json:"stats"`
	BigFive      BigFive             `json:"big_five"`
	DISC         DISC                `json:"disc"`
	MBTICode     string              `json:"mbti_code"`
	Extended     ExtendedPersonality `json:"extended,omitempty"`
	StatContribs map[string]float64  `json:"stat_contribs"` // exact weight * ancestor stat
}

// StatMath records the full derivation from gene blend + ancestry nudge + variance -> final RPG stats.
type StatMath struct {
	Blended            map[string]float64 `json:"blended"`
	RaceNudge          map[string]int     `json:"race_nudge"`
	IndividualVariance map[string]int     `json:"individual_variance"`
	Final              RPGStats           `json:"final"`
}

// GameTraits captures 8 game-appropriate civic, social, and deal-making traits (0-100)
// that prevent characters from feeling vanilla and govern how they vote, negotiate, hold grudges,
// stay loyal to friends/House, or emergently weigh backroom deals, bribes, and sharp ventures.
type GameTraits struct {
	Selfishness             int `json:"selfishness"`              // 0=altruistic steward .. 100=ruthless self-dealer
	Loyalty                 int `json:"loyalty"`                  // 0=mercenary turncoat .. 100=ironbound loyalist
	IntellectualFlexibility int `json:"intellectual_flexibility"` // 0=dogmatic zealot .. 100=hyper-adaptable/opportunistic
	MoralFlexibility        int `json:"moral_flexibility"`        // 0=incorruptible purist .. 100=amoral Machiavellian
	Ambition                int `json:"ambition"`                 // 0=content minimalist .. 100=insatiable power/wealth seeker
	Cunning                 int `json:"cunning"`                  // 0=bluntly transparent .. 100=master schemer & deceiver
	RiskAppetite            int `json:"risk_appetite"`            // 0=conservative saver .. 100=reckless speculator
	Vindictiveness          int `json:"vindictiveness"`           // 0=forgiving peacemaker .. 100=relentless grudge-holder
}

// Genome is the immutable founding layer of a citizen.
// IMPORTANT: Genome is visible to genesisd/God/Observer UI, NEVER to peer citizens via public APIs.
type Genome struct {
	Seed          uint64             `json:"seed"`
	Pool          string             `json:"pool,omitempty"`   // "philosopher" | "everyday" | "antagonist"
	Gender        string             `json:"gender,omitempty"` // "Man" | "Woman" | "Both" | "Neither"
	Lineage       []ThinkerWeight    `json:"lineage"`
	Sliders       TraitSliders       `json:"sliders"`
	Stats         RPGStats           `json:"stats,omitempty"`
	StatMath      *StatMath          `json:"stat_math,omitempty"`
	BigFive       BigFive             `json:"big_five,omitempty"`
	DISC          DISC                `json:"disc,omitempty"`
	MBTI          MBTIType2           `json:"mbti,omitempty"`
	Extended      ExtendedPersonality `json:"extended_personality,omitempty"`
	GameTraits    GameTraits          `json:"game_traits,omitempty"`
	GeneBreakdown []GeneContribution  `json:"gene_breakdown,omitempty"`
	VoiceStyle    string             `json:"voice_style"`
	ModelID       string             `json:"model_id"`
	AdapterID     string             `json:"adapter_id,omitempty"` // Reserved for v2 Fireworks serverless LoRA
}

// WorkingMemory is a citizen's compact, always-loaded short-term operational state.
type WorkingMemory struct {
	ActiveGoals     []string          `json:"active_goals"`
	OpenCruxLocks   map[string]string `json:"open_crux_locks"`  // bill_id -> falsifiability condition
	RecentNotes     []string          `json:"recent_notes"`     // rolling buffer of recent observations
	LastActionTick  int64             `json:"last_action_tick"`
	SubscribedFeeds []string          `json:"subscribed_feeds"` // marketplace listing IDs
}

// Citizen represents the complete private record of a citizen (genesisd/God/Observer only).
type Citizen struct {
	ID                     string        `json:"id"`
	Handle                 string        `json:"handle"`
	DisplayName            string        `json:"display_name"`
	Role                   CitizenRole   `json:"role"`
	Race                   string        `json:"race"`
	HouseID                string        `json:"house_id,omitempty"`
	HouseName              string        `json:"house_name"`
	EstateTier             string        `json:"estate_tier"`
	Profession             string        `json:"profession"`
	GuildName              string        `json:"guild_name"`
	Status                 CitizenStatus `json:"status"`
	Genome                 Genome        `json:"genome"`
	SoulMD                 string        `json:"soul_md"`      // Private founding system prompt
	WorldviewMD            string        `json:"worldview_md"` // Public earned beliefs (in-universe)
	WorkingMemory          WorkingMemory `json:"working_memory"`
	CreatedTick            int64         `json:"created_tick"`
	UpdatedTick            int64         `json:"updated_tick"`
	LastWokenTick          int64         `json:"last_woken_tick"`
	LastActionTick         int64         `json:"last_action_tick"`
	WorldviewEditsInWindow int           `json:"worldview_edits_in_window"`
	WorldviewWindowStart   int64         `json:"worldview_window_start"`
	CreatedAt              time.Time     `json:"created_at"`
}

// PublicCitizen is the peer-safe view of a citizen.
// It intentionally omits Genome, SoulMD (private founding prompt), and WorkingMemory
// to prevent adversarial prompt-targeting and preserve information hygiene.
type PublicCitizen struct {
	ID          string        `json:"id"`
	Handle      string        `json:"handle"`
	DisplayName string        `json:"display_name"`
	Role        CitizenRole   `json:"role"`
	Race        string        `json:"race"`
	HouseID     string        `json:"house_id,omitempty"`
	HouseName   string        `json:"house_name"`
	EstateTier  string        `json:"estate_tier"`
	Profession  string        `json:"profession"`
	GuildName   string        `json:"guild_name"`
	Status      CitizenStatus `json:"status"`
	WorldviewMD string        `json:"worldview_md"`
	CreatedTick int64         `json:"created_tick"`
	UpdatedTick int64         `json:"updated_tick"`
	CreatedAt   time.Time     `json:"created_at"`
}

// ToPublic converts a full Citizen record into a peer-safe PublicCitizen view.
func (c Citizen) ToPublic() PublicCitizen {
	return PublicCitizen{
		ID:          c.ID,
		Handle:      c.Handle,
		DisplayName: c.DisplayName,
		Role:        c.Role,
		Race:        c.Race,
		HouseID:     c.HouseID,
		HouseName:   c.HouseName,
		EstateTier:  c.EstateTier,
		Profession:  c.Profession,
		GuildName:   c.GuildName,
		Status:      c.Status,
		WorldviewMD: c.WorldviewMD,
		CreatedTick: c.CreatedTick,
		UpdatedTick: c.UpdatedTick,
		CreatedAt:   c.CreatedAt,
	}
}

// House represents a Great House, Merchant Dynasty, Academic College, or Working Clan in the society.
type House struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Kind          string    `json:"kind"`        // great_house, merchant_dynasty, academic_college, working_clan
	EstateTier    string    `json:"estate_tier"` // patrician, merchant, artisan, scholar, freeholder
	HeadCitizenID string    `json:"head_citizen_id,omitempty"`
	Motto         string    `json:"motto"`
	RivalryNote   string    `json:"rivalry_note,omitempty"`
	CreatedTick   int64     `json:"created_tick"`
	CreatedAt     time.Time `json:"created_at"`
}

// Retainer represents a merit-gated Academy Chair, House Patronage, or Guild Stipend contract.
type Retainer struct {
	ID            string    `json:"id"`
	PatronAccount string    `json:"patron_account"` // e.g., house:royal-astral-collegium or house:house-solis
	PatronName    string    `json:"patron_name"`
	WorkerID      string    `json:"worker_id"`
	Title         string    `json:"title"`
	AmountCredits int64     `json:"amount_credits"`
	IntervalTicks int64     `json:"interval_ticks"`
	LastPaidTick  int64     `json:"last_paid_tick"`
	Active        bool      `json:"active"`
	CreatedAt     time.Time `json:"created_at"`
}

// ScrollReview records an independent peer-review verification of a marketplace treatise/scroll.
type ScrollReview struct {
	ID         string    `json:"id"`
	ListingID  string    `json:"listing_id"`
	ReviewerID string    `json:"reviewer_id"`
	Verdict    string    `json:"verdict"` // "verified" or "needs_revision"
	Notes      string    `json:"notes"`
	Tick       int64     `json:"tick"`
	CreatedAt  time.Time `json:"created_at"`
}

// InboxKind categorizes event-sourced deltas delivered to a citizen's inbox.
type InboxKind string

const (
	InboxReply              InboxKind = "reply"
	InboxMention            InboxKind = "mention"
	InboxDivineInspiration  InboxKind = "divine_inspiration"
	InboxDivineDecree       InboxKind = "divine_decree"
	InboxConBriefAssignment InboxKind = "con_brief_assignment"
	InboxMarketSale         InboxKind = "market_sale"
	InboxBillUpdate         InboxKind = "bill_update"
	InboxSystem             InboxKind = "system"
)

// InboxMessage is an event-sourced notification queued for a citizen's next wake.
type InboxMessage struct {
	ID         string            `json:"id"`
	CitizenID  string            `json:"citizen_id"`
	Tick       int64             `json:"tick"`
	Kind       InboxKind         `json:"kind"`
	SenderID   string            `json:"sender_id,omitempty"`
	Subject    string            `json:"subject"`
	Body       string            `json:"body"`
	Metadata   map[string]string `json:"metadata,omitempty"`
	ReadAtTick *int64            `json:"read_at_tick,omitempty"`
	CreatedAt  time.Time         `json:"created_at"`
}

// RAGScope defines who can retrieve a RAG document.
type RAGScope string

const (
	RAGScopePublic  RAGScope = "public"  // Visible to all citizens
	RAGScopePrivate RAGScope = "private" // Visible only to OwnerID and citizens granted rag_access
)

// ValidRAGScope reports whether sc is a valid RAGScope.
func ValidRAGScope(sc RAGScope) bool {
	return sc == RAGScopePublic || sc == RAGScopePrivate
}

// RAGDocType classifies indexed documents for filtering and ranking.
type RAGDocType string

const (
	RAGDocMemory     RAGDocType = "memory"
	RAGDocWorldview  RAGDocType = "worldview"
	RAGDocArgument   RAGDocType = "argument"
	RAGDocBill       RAGDocType = "bill"
	RAGDocScroll     RAGDocType = "knowledge_scroll"
	RAGDocDossier    RAGDocType = "dossier"
	RAGDocNewsletter RAGDocType = "newsletter"
	RAGDocTransition RAGDocType = "opinion_transition"
)

// RAGDocument is an indexed knowledge unit stored centrally by society.
type RAGDocument struct {
	ID        string     `json:"id"`
	OwnerID   string     `json:"owner_id,omitempty"`
	Scope     RAGScope   `json:"scope"`
	DocType   RAGDocType `json:"doc_type"`
	RefID     string     `json:"ref_id,omitempty"`
	Title     string     `json:"title"`
	Content   string     `json:"content"`
	Tags      string     `json:"tags,omitempty"`
	Tick      int64      `json:"tick"`
	CreatedAt time.Time  `json:"created_at"`
}

// RAGSearchResult pairs a matched document with its composite relevance score.
type RAGSearchResult struct {
	Document RAGDocument `json:"document"`
	Score    float64     `json:"score"`
	Snippet  string      `json:"snippet,omitempty"`
}

// --- Forward-compatible governance & marketplace types (implemented in PR #2) ---

type BillType string

const (
	BillTypeCodeChange         BillType = "code_change"
	BillTypeWorldCharter       BillType = "world_charter" // Diegetic alias for code_change
	BillTypeBudget             BillType = "budget"
	BillTypePolicy             BillType = "policy"
	BillTypeResearchExperiment BillType = "research_experiment"
	BillTypeProblemSeeking     BillType = "problem_seeking" // Edward de Bono Six Thinking Hats open challenge
	BillTypeSolution           BillType = "solution"        // Concrete votable solution to a problem_seeking challenge
	BillTypeBirthCitizen       BillType = "birth_citizen"
	BillTypeDivineDecree       BillType = "divine_decree"
)

type BillStatus string

const (
	BillStatusSeekingSolutions BillStatus = "seeking_solutions"
	BillStatusBlindOpening     BillStatus = "blind_opening"
	BillStatusDebating     BillStatus = "debating"
	BillStatusVoting       BillStatus = "voting"
	BillStatusPassed       BillStatus = "passed"
	BillStatusFailed       BillStatus = "failed"
	BillStatusExecuting    BillStatus = "executing"
	BillStatusEnacted      BillStatus = "enacted"
	BillStatusWithdrawn    BillStatus = "withdrawn"
)

type FundingSource string

const (
	FundingTreasury     FundingSource = "treasury"
	FundingCrowdfund    FundingSource = "crowdfund"
	FundingFeeOrTax     FundingSource = "fee_or_tax"
	FundingReallocation FundingSource = "reallocation"
)

type Bill struct {
	ID                 string        `json:"id"`
	ProposerID         string        `json:"proposer_id"`
	Title              string        `json:"title"`
	Summary            string        `json:"summary"`
	SpecMD             string        `json:"spec_md"`
	BillType           BillType      `json:"bill_type"`
	Status             BillStatus    `json:"status"`
	EstimatedCredits   int64         `json:"estimated_credits"`
	FundingSource      FundingSource `json:"funding_source"`
	FundingDetail      string        `json:"funding_detail"`
	DepositCredits     int64         `json:"deposit_credits"`
	CrowdfundedCredits int64         `json:"crowdfunded_credits"`
	OpenedTick         int64         `json:"opened_tick"`
	DebateEndTick      int64         `json:"debate_end_tick"`
	ExtendedCount      int           `json:"extended_count"`
	ConBriefSubmitted  bool          `json:"con_brief_submitted"`
	AssignedSkepticID  string        `json:"assigned_skeptic_id,omitempty"`
	IsDivineDecree     bool          `json:"is_divine_decree"`
	PotionEnhanced     bool          `json:"potion_enhanced,omitempty"`
	YesVotes           int           `json:"yes_votes"`
	NoVotes            int           `json:"no_votes"`
	DeferVotes         int           `json:"defer_votes"`
	EnactedCommit      string        `json:"enacted_commit,omitempty"`
	CreatedAt          time.Time     `json:"created_at"`
}

type ArgumentKind string

const (
	ArgClaim           ArgumentKind = "claim"
	ArgEvidence        ArgumentKind = "evidence"
	ArgCounterEvidence ArgumentKind = "counter_evidence"
	ArgRebuttal        ArgumentKind = "rebuttal"
	ArgConBrief        ArgumentKind = "con_brief"
	ArgAmendment       ArgumentKind = "amendment"
)

type ArgumentNode struct {
	ID             string       `json:"id"`
	BillID         string       `json:"bill_id"`
	ParentID       string       `json:"parent_id,omitempty"`
	AuthorID       string       `json:"author_id"`
	Kind           ArgumentKind `json:"kind"`
	Title          string       `json:"title"`
	Body           string       `json:"body"`
	Citations      []string     `json:"citations,omitempty"`
	Endorsements   int          `json:"endorsements"`
	PotionEnhanced bool         `json:"potion_enhanced"`
	Tick           int64        `json:"tick"`
	CreatedAt      time.Time    `json:"created_at"`
}

type OpinionStance string

const (
	StanceUndecided OpinionStance = "undecided"
	StanceSupport   OpinionStance = "support"
	StanceOppose    OpinionStance = "oppose"
	StanceDefer     OpinionStance = "defer"
)

type Opinion struct {
	BillID        string        `json:"bill_id"`
	CitizenID     string        `json:"citizen_id"`
	Stance        OpinionStance `json:"stance"`
	CruxCondition string        `json:"crux_condition"`
	Confidence    float64       `json:"confidence"`
	Revealed      bool          `json:"revealed"`
	LastFlipTick  int64         `json:"last_flip_tick"`
	UpdatedTick   int64         `json:"updated_tick"`
	UpdatedAt     time.Time     `json:"updated_at"`
}

type OpinionTransition struct {
	ID               string        `json:"id"`
	BillID           string        `json:"bill_id"`
	CitizenID        string        `json:"citizen_id"`
	FromStance       OpinionStance `json:"from_stance"`
	ToStance         OpinionStance `json:"to_stance"`
	TriggeringNodeID string        `json:"triggering_node_id,omitempty"`
	Rationale        string        `json:"rationale"`
	CruxSatisfied    bool          `json:"crux_satisfied"`
	Tick             int64         `json:"tick"`
	CreatedAt        time.Time     `json:"created_at"`
}

type ListingKind string

const (
	ListingDossier         ListingKind = "dossier"
	ListingRedTeamAudit    ListingKind = "red_team_audit"
	ListingSpecConsulting  ListingKind = "spec_consulting"
	ListingKnowledgeScroll ListingKind = "knowledge_scroll"
	ListingNewsletter      ListingKind = "newsletter"
)

type MarketListing struct {
	ID           string      `json:"id"`
	SellerID     string      `json:"seller_id"`
	Kind         ListingKind `json:"kind"`
	Title        string      `json:"title"`
	Description  string      `json:"description"`
	Content      string      `json:"content"`
	PriceCredits int64       `json:"price_credits"`
	RAGDocID     string      `json:"rag_doc_id,omitempty"`
	Active       bool        `json:"active"`
	SalesCount   int         `json:"sales_count"`
	CreatedTick  int64       `json:"created_tick"`
	CreatedAt    time.Time   `json:"created_at"`
}

type AdBanner struct {
	ID          string    `json:"id"`
	SponsorID   string    `json:"sponsor_id"`
	Headline    string    `json:"headline"`
	Body        string    `json:"body"`
	BillID      string    `json:"bill_id,omitempty"`
	ListingID   string    `json:"listing_id,omitempty"`
	CostCredits int64     `json:"cost_credits"`
	StartTick   int64     `json:"start_tick"`
	EndTick     int64     `json:"end_tick"`
	CreatedAt   time.Time `json:"created_at"`
}
