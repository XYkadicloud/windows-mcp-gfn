package tools

import (
	"encoding/json"
	"fmt"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
	"github.com/difyz9/windows-mcp-go/internal/mcp"
)

// CaptureFramesTool 连续抓多帧、缩成网格、拼成一张带时间帧戳的 PNG。
// 这是给 AI 主动调用的「视频/动画观察」工具：一次调用即可看到一段时间里画面
// 如何变化。普通静态桌面与游戏画面仍应使用 Screenshot-Tool（单帧，更快更清晰）。
func CaptureFramesTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Capture-Frames-Tool",
		Description: "Capture MULTIPLE frames over time and return ONE stitched contact-sheet PNG. " +
			"Each tile is labelled '#NN HH:MM:SS.mmm +NNNms' (frame index, wall-clock timestamp, offset from first frame). " +
			"The response contains a REAL MCP image content block plus JSON metadata with every frame's timestamp. " +
			"Designed for AI agents that need to inspect video playback, animations, cutscenes, loading progress or a queue over time -- " +
			"call this ONCE instead of spamming Screenshot-Tool. For ordinary static screens and normal games, Screenshot-Tool is still faster and sharper. " +
			"Use region=[x,y,w,h] to watch only part of the screen. The sheet can be handed to a local vision model (e.g. Ollama llava / qwen2-vl) for a one-shot summary.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"count": map[string]interface{}{
					"type": "integer", "default": 6, "minimum": 1, "maximum": 24,
					"description": "how many frames to capture",
				},
				"interval_ms": map[string]interface{}{
					"type": "integer", "default": 250, "minimum": 0, "maximum": 60000,
					"description": "delay between frames; total wall time is roughly (count-1)*interval_ms",
				},
				"cols": map[string]interface{}{
					"type": "integer", "default": 3, "minimum": 1, "maximum": 6,
					"description": "grid columns; rows = ceil(count/cols)",
				},
				"thumb_width": map[string]interface{}{
					"type": "integer", "default": 480, "minimum": 120, "maximum": 960,
					"description": "width of each tile in pixels; height follows the source aspect ratio",
				},
				"show_timestamp": map[string]interface{}{
					"type": "boolean", "default": true,
					"description": "draw the frame number / clock time / offset label on each tile",
				},
				"region": map[string]interface{}{
					"type": "array", "description": "optional [x,y,width,height] to watch only part of the screen",
					"items":    map[string]interface{}{"type": "integer"},
					"minItems": 4, "maxItems": 4,
				},
				"format": map[string]interface{}{
					"type": "string", "enum": []string{"png", "jpeg"}, "default": "png",
					"description": "contact-sheet image format; jpeg is much smaller for large sheets",
				},
				"quality": map[string]interface{}{
					"type": "integer", "default": 75, "minimum": 1, "maximum": 100,
					"description": "JPEG quality; ignored for png",
				},
			},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			spec := desktop.FrameSpec{
				Count:      intArgD(params, "count", 6),
				IntervalMs: intArgD(params, "interval_ms", 250),
				Cols:       intArgD(params, "cols", 3),
				ThumbWidth: intArgD(params, "thumb_width", 480),
				ShowTime:   boolArg(params, "show_timestamp", true),
				Format:     strArg(params, "format", "png"),
				Quality:    intArgD(params, "quality", 75),
			}
			if raw, ok := params["region"].([]interface{}); ok && len(raw) == 4 {
				x, ok1 := toInt(raw[0])
				y, ok2 := toInt(raw[1])
				w, ok3 := toInt(raw[2])
				h, ok4 := toInt(raw[3])
				if !ok1 || !ok2 || !ok3 || !ok4 || w <= 0 || h <= 0 {
					return nil, fmt.Errorf("region must be [x,y,width,height] with positive width/height")
				}
				spec.Region = [4]int{x, y, w, h}
			}

			sheet, err := service.CaptureFrameSheet(spec)
			if err != nil {
				return nil, err
			}
			meta, _ := json.Marshal(map[string]interface{}{
				"ok":             true,
				"mime":           sheet.Mime,
				"backend":        "gdi_bitblt_multiframe_box_downscale",
				"frame_count":    len(sheet.Frames),
				"sheet_width":    sheet.Width,
				"sheet_height":   sheet.Height,
				"thumb_width":    sheet.ThumbW,
				"thumb_height":   sheet.ThumbH,
				"cols":           sheet.Cols,
				"rows":           sheet.Rows,
				"region":         sheet.Region,
				"base64_chars":   len(sheet.ImageBase64),
				"frames":         sheet.Frames,
				"hint":           "把这张拼图连同 frames 元数据交给视觉模型（如本地 Ollama 的 llava / qwen2-vl）即可一次总结多帧变化；普通静态画面/游戏用 Screenshot-Tool。",
				"timestamp_note": "每帧时间是采集瞬间的本机墙钟时间，帧戳已直接绘制在对应缩略图下方。",
			})
			return []mcp.Content{
				mcp.ImageContent(sheet.ImageBase64, sheet.Mime),
				mcp.TextContent(string(meta)),
			}, nil
		},
	}
}
