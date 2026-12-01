package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/protomaps/go-pmtiles/pmtiles"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintf(os.Stderr, "usage: go run ./cmd/inspect <path>\n")
		os.Exit(1)
	}

	_ = context.Background()

	file, err := os.Open(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "open: %v\n", err)
		os.Exit(1)
	}
	defer file.Close()

	headerBytes := make([]byte, pmtiles.HeaderV3LenBytes)
	_, err = file.ReadAt(headerBytes, 0)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read header: %v\n", err)
		os.Exit(1)
	}

	header, err := pmtiles.DeserializeHeader(headerBytes)
	if err != nil {
		fmt.Fprintf(os.Stderr, "deserialize header: %v\n", err)
		os.Exit(1)
	}

	m := map[string]any{
		"spec_version":         header.SpecVersion,
		"root_offset":          header.RootOffset,
		"root_length":          header.RootLength,
		"metadata_offset":      header.MetadataOffset,
		"metadata_length":      header.MetadataLength,
		"leaf_dirs_offset":     header.LeafDirectoryOffset,
		"leaf_dirs_length":     header.LeafDirectoryLength,
		"tile_data_offset":     header.TileDataOffset,
		"tile_data_length":     header.TileDataLength,
		"num_addressed_tiles":  header.AddressedTilesCount,
		"num_tile_entries":     header.TileEntriesCount,
		"num_tile_contents":    header.TileContentsCount,
		"clustered":            header.Clustered,
		"internal_compression": fmt.Sprintf("%d", header.InternalCompression),
		"tile_compression":     fmt.Sprintf("%d", header.TileCompression),
		"tile_type":            fmt.Sprintf("%d", header.TileType),
		"min_zoom":             header.MinZoom,
		"max_zoom":             header.MaxZoom,
		"min_lon_e7":           header.MinLonE7,
		"min_lat_e7":           header.MinLatE7,
		"max_lon_e7":           header.MaxLonE7,
		"max_lat_e7":           header.MaxLatE7,
		"center_zoom":          header.CenterZoom,
		"center_lon_e7":        header.CenterLonE7,
		"center_lat_e7":        header.CenterLatE7,
	}

	if header.MetadataOffset > 0 && header.MetadataLength > 0 {
		metaBytes := make([]byte, header.MetadataLength)
		_, err := file.ReadAt(metaBytes, int64(header.MetadataOffset))
		if err != nil {
			fmt.Fprintf(os.Stderr, "read metadata: %v\n", err)
		} else {
			metaDecoded, err := pmtiles.DeserializeMetadataBytes(bytes.NewReader(metaBytes), header.InternalCompression)
			if err != nil {
				fmt.Fprintf(os.Stderr, "deserialize metadata: %v\n", err)
			} else {
				m["metadata_raw"] = string(metaDecoded)
				var parsed map[string]any
				if err := json.Unmarshal(metaDecoded, &parsed); err == nil {
					m["metadata_parsed"] = parsed
				}
			}
		}
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")

	if err := enc.Encode(m); err != nil {
		fmt.Fprintf(os.Stderr, "encode: %v\n", err)
		os.Exit(1)
	}
}
