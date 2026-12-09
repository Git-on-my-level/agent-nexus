package primitives

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"sort"

	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/storagecodec"
)

const (
	cardUpdateManifestLeafSize = 8
	cardUpdateManifestMaxDepth = 32
)

type cardUpdateManifestNode struct {
	ID    string   `json:"id"`
	Atoms []string `json:"atoms"`
	Depth int      `json:"depth"`
}

func cardUpdateManifestID(prefix string, atoms []string) string {
	raw, _ := json.Marshal(atoms)
	sum := sha256.Sum256(raw)
	return prefix + base64.RawURLEncoding.EncodeToString(sum[:])
}

func cardUpdateAtoms(wrapper map[string]any, legacy map[string]any, refs string) ([]string, error) {
	payload := cloneMap(workMap(wrapper["payload"]))
	delete(payload, "list_deltas")
	delete(payload, "plan_activity")
	for field, value := range legacy {
		payload[field] = value
	}
	copy := cloneMap(wrapper)
	copy["payload"] = payload
	raw, err := json.Marshal(copy)
	if err != nil {
		return nil, err
	}
	// Match the legacy event trigger's two structured columns. Keep whole
	// strings, since a bare legacy ID (or an alias added later) can be prose.
	atoms := append(resourceaccess.StructuredReferenceAtoms(string(raw)), resourceaccess.StructuredReferenceAtoms(refs)...)
	slices.Sort(atoms)
	return slices.Compact(atoms), nil
}

func storeCardUpdateManifest(ctx context.Context, tx *accessTx, event preparedEvent) (string, error) {
	var wrapper map[string]any
	if err := json.Unmarshal([]byte(event.PayloadJSON), &wrapper); err != nil {
		return "", err
	}
	atoms, err := cardUpdateAtoms(wrapper, event.cardUpdate.legacy, event.RefsJSON)
	if err != nil {
		return "", err
	}
	root := cardUpdateManifestID(resourceaccess.CardUpdateManifestSetPrefix, atoms)
	if depth, err := cardUpdateManifestDepth(ctx, tx, root); err != nil || depth >= 0 {
		return root, err
	}

	var nodes []cardUpdateManifestNode
	var bodies []string
	targets := func(atoms []string) []string {
		targets := make([]string, 0, len(atoms))
		for _, atom := range atoms {
			if len(atom) <= resourceaccess.LongAtomBytes {
				targets = append(targets, atom)
				continue
			}
			key := resourceaccess.AtomKey(atom)
			id := resourceaccess.CardUpdateManifestAtomPrefix + key
			nodes = append(nodes, cardUpdateManifestNode{ID: id, Atoms: []string{}})
			bodies = append(bodies, atom)
			targets = append(targets, resourceaccess.AtomBodyPrefix+key)
		}
		return targets
	}
	if event.cardUpdate.previous != nil {
		previous, err := cardUpdateAtoms(wrapper, event.cardUpdate.previous, event.RefsJSON)
		if err != nil {
			return "", err
		}
		// A parent edge represents a union. Reuse it only when its full
		// legacy atom set is a subset; a deletion must never inherit old refs.
		parent := cardUpdateManifestID(resourceaccess.CardUpdateManifestSetPrefix, previous)
		if added, ok := cardUpdateManifestExtension(previous, atoms); ok {
			depth, err := cardUpdateManifestDepth(ctx, tx, parent)
			if err != nil {
				return "", err
			}
			if depth >= 0 && depth < cardUpdateManifestMaxDepth {
				extension := append(targets(added), parent)
				nodes = append(nodes, cardUpdateManifestNode{ID: root, Atoms: extension, Depth: depth + 1})
			}
		}
	}
	if len(nodes) == 0 {
		// Checkpoints and replacements use a bounded-fanout tree. A cap on
		// successive extensions bounds ownership traversal depth.
		snapshot := cardUpdateManifestTree(root, targets(atoms))
		nodes = append(nodes, snapshot...)
	}

	if len(bodies) > 0 {
		raw, err := json.Marshal(bodies)
		if err != nil {
			return "", err
		}
		body := "CAST(j.value AS BLOB)"
		if storagecodec.StorageCompressionPhase2 {
			body = "anx_storage_pack_atom(" + body + ")"
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO resource_access_atom_bodies(atom_key,body)
SELECT unhex(`+resourceaccess.AtomKeySQL("j.value")+`),`+body+`
FROM json_each(?) j WHERE NOT EXISTS(
	SELECT 1 FROM resource_access_atom_bodies WHERE atom_key=unhex(`+resourceaccess.AtomKeySQL("j.value")+`)
) ON CONFLICT(atom_key) DO NOTHING`, string(raw)); err != nil {
			return "", err
		}
	}
	raw, err := json.Marshal(nodes)
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO card_update_manifest_nodes(id,atoms_json,extension_depth)
SELECT json_extract(value,'$.id'),json_extract(value,'$.atoms'),json_extract(value,'$.depth')
FROM json_each(?) WHERE true ON CONFLICT(id) DO NOTHING`, string(raw))
	return root, err
}

func cardUpdateManifestDepth(ctx context.Context, tx *accessTx, id string) (int, error) {
	var depth int
	err := tx.QueryRowContext(ctx, `SELECT extension_depth FROM card_update_manifest_nodes WHERE id=?`, id).Scan(&depth)
	if errors.Is(err, sql.ErrNoRows) {
		return -1, nil
	}
	return depth, err
}

func cardUpdateManifestExtension(previous, current []string) ([]string, bool) {
	var added []string
	for _, atom := range current {
		if len(previous) > 0 && atom == previous[0] {
			previous = previous[1:]
		} else {
			added = append(added, atom)
		}
	}
	return added, len(previous) == 0 && len(added) > 0 && len(added) < cardUpdateManifestLeafSize
}

func cardUpdateManifestTree(root string, values []string) []cardUpdateManifestNode {
	type hashedAtom struct {
		digest [sha256.Size]byte
		value  string
	}
	hashed := make([]hashedAtom, 0, len(values))
	for _, atom := range values {
		hashed = append(hashed, hashedAtom{digest: sha256.Sum256([]byte(atom)), value: atom})
	}
	slices.SortStableFunc(hashed, func(a, b hashedAtom) int {
		return bytes.Compare(a.digest[:], b.digest[:])
	})
	var nodes []cardUpdateManifestNode
	var build func([]hashedAtom, int) string
	build = func(atoms []hashedAtom, bit int) string {
		var targets []string
		if len(atoms) <= cardUpdateManifestLeafSize || bit == sha256.Size*8 {
			targets = make([]string, len(atoms))
			for i, atom := range atoms {
				targets[i] = atom.value
			}
		} else {
			mask := byte(0x80 >> (bit % 8))
			right := sort.Search(len(atoms), func(i int) bool {
				return atoms[i].digest[bit/8]&mask != 0
			})
			if right == 0 || right == len(atoms) {
				return build(atoms, bit+1)
			}
			targets = []string{build(atoms[:right], bit+1), build(atoms[right:], bit+1)}
		}
		id := cardUpdateManifestID("$m$", targets)
		nodes = append(nodes, cardUpdateManifestNode{ID: id, Atoms: targets})
		return id
	}
	build(hashed, 0)
	nodes[len(nodes)-1].ID = root
	return nodes
}
