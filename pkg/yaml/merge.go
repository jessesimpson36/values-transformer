// Package yamlpath provides merge operations for yaml.Node trees.
package yamlpath

import (
	"gopkg.in/yaml.v3"
)

// MergeNodes merges the overlay node on top of the base node.
// Both must be MappingNodes (or DocumentNodes wrapping MappingNodes).
// Keys in overlay take precedence. The base node is modified in place.
// This is used to merge user values on top of chart defaults.
func MergeNodes(base, overlay *yaml.Node) *yaml.Node {
	baseMap := resolve(base)
	overlayMap := resolve(overlay)

	if baseMap == nil {
		return overlay
	}
	if overlayMap == nil {
		return base
	}
	if baseMap.Kind != yaml.MappingNode || overlayMap.Kind != yaml.MappingNode {
		// If either is not a mapping, overlay wins entirely
		return overlay
	}

	mergeMapping(baseMap, overlayMap)
	return base
}

// mergeMapping merges overlay mapping entries into base mapping.
func mergeMapping(base, overlay *yaml.Node) {
	for i := 0; i < len(overlay.Content)-1; i += 2 {
		oKey := overlay.Content[i]
		oVal := overlay.Content[i+1]

		found := false
		for j := 0; j < len(base.Content)-1; j += 2 {
			bKey := base.Content[j]
			bVal := base.Content[j+1]

			if bKey.Value == oKey.Value {
				found = true
				// Overlay key comments win (preserves user comments over defaults)
				bKey.HeadComment = oKey.HeadComment
				bKey.LineComment = oKey.LineComment
				bKey.FootComment = oKey.FootComment
				if bVal.Kind == yaml.MappingNode && oVal.Kind == yaml.MappingNode {
					// Recursively merge mappings
					mergeMapping(bVal, oVal)
				} else {
					// Overlay value wins
					base.Content[j+1] = oVal
				}
				break
			}
		}

		if !found {
			// Add the new key-value pair from overlay
			base.Content = append(base.Content, Clone(oKey), Clone(oVal))
		}
	}
}
