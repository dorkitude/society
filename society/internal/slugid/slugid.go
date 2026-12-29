package slugid

import (
	"crypto/rand"
	"encoding/binary"
	"strings"
	"unicode"
)

// WordList contains 128 crisp, unmistakable English nouns/adjectives (each 1-2 LLM tokens)
// used for argument cyphers and bill/listing slug collision disambiguation.
var WordList = []string{
	"acorn", "alder", "amber", "anchor", "anvil", "apricot", "arch", "aspen",
	"badger", "bamboo", "banjo", "banyan", "barley", "basalt", "beacon", "beaver",
	"birch", "bison", "boulder", "bramble", "breeze", "bronze", "cairn", "canyon",
	"caribou", "cedar", "chalk", "cinder", "citrus", "clover", "cobalt", "comet",
	"compass", "condor", "copper", "coral", "cougar", "crane", "creek", "cricket",
	"cypress", "dahlia", "delta", "dolphin", "drift", "dune", "eagle", "ebony",
	"elder", "elm", "ember", "ermine", "falcon", "fennel", "fern", "finch",
	"flint", "forest", "fossil", "fox", "garnet", "gecko", "ginger", "glacier",
	"gopher", "granite", "grove", "harbor", "hazel", "heron", "hickory", "horizon",
	"ibex", "indigo", "iris", "ivory", "jackal", "jade", "jasper", "juniper",
	"kestrel", "kelp", "kiwi", "lagoon", "lantern", "larch", "laurel", "lemon",
	"linden", "lynx", "magpie", "mango", "maple", "marble", "meadow", "melon",
	"merlin", "mesa", "minnow", "moose", "moss", "mulberry", "narwhal", "nectar",
	"nutmeg", "oak", "obsidian", "ochre", "octopus", "olive", "onyx", "opal",
	"orchard", "oriole", "osprey", "otter", "owl", "panda", "papaya", "pebble",
	"pelican", "pepper", "pine", "plum", "poplar", "potato", "prism", "puffin",
	"quartz", "quince", "raven", "redwood", "reed", "ridge", "river", "robin",
	"saffron", "sage", "salmon", "sandal", "sequoia", "shale", "sparrow", "spruce",
	"starling", "summit", "sycamore", "tangerine", "thistle", "timber", "tomato", "topaz",
	"toucan", "tulip", "tundra", "turnip", "umber", "urchin", "valley", "velvet",
	"verbena", "walnut", "walrus", "willow", "wombat", "wren", "yarrow", "zephyr",
}

var slugStopwords = map[string]bool{
	"a": true, "an": true, "the": true, "of": true, "for": true, "to": true,
	"in": true, "on": true, "at": true, "by": true, "with": true, "and": true,
	"or": true, "is": true, "be": true, "our": true, "all": true,
}

// TitleSlug derives a concise, meaningful lowercase hyphenated slug from a title
// (e.g., "Open Ledger Act: Mandatory Audit" -> "open-ledger-act-mandatory").
// Falls back to a 4-word English cypher if the title has no ASCII alphanumeric words.
func TitleSlug(title string, maxWords int) string {
	if maxWords <= 0 {
		maxWords = 4
	}
	rawTokens := strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
	})
	var kept []string
	for _, tok := range rawTokens {
		if slugStopwords[tok] && len(rawTokens) > 2 {
			continue
		}
		if len(tok) > 16 {
			tok = tok[:16]
		}
		kept = append(kept, tok)
		if len(kept) >= maxWords {
			break
		}
	}
	if len(kept) == 0 {
		for _, tok := range rawTokens {
			if tok != "" {
				kept = append(kept, tok)
				if len(kept) >= maxWords {
					break
				}
			}
		}
	}
	if len(kept) == 0 {
		return WordCypher(4)
	}
	slug := strings.Join(kept, "-")
	// Ensure first rune is alphanumeric so slug is always URL/branch/ID safe.
	if r := rune(slug[0]); !unicode.IsLetter(r) && !unicode.IsDigit(r) {
		return WordCypher(4)
	}
	return slug
}

// WordCypher generates n distinct random readable English words joined by hyphens
// (e.g., "potato-tomato-walrus-octopus").
func WordCypher(n int) string {
	if n <= 0 {
		n = 3
	}
	if n > len(WordList) {
		n = len(WordList)
	}
	used := make(map[int]bool, n)
	words := make([]string, 0, n)
	for len(words) < n {
		idx := cryptoRandInt(len(WordList))
		if used[idx] {
			continue
		}
		used[idx] = true
		words = append(words, WordList[idx])
	}
	return strings.Join(words, "-")
}

func cryptoRandInt(max int) int {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0
	}
	return int(binary.LittleEndian.Uint64(b[:]) % uint64(max))
}
