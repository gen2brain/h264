package avc

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

func traceStreams(t *testing.T) []string {
	t.Helper()

	env := os.Getenv("CONFORMANCE_DIR")
	if env == "" {
		t.Skip("set CONFORMANCE_DIR")
	}

	var streams []string

	for dir := range strings.SplitSeq(env, ":") {
		_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}

			switch strings.ToLower(filepath.Ext(path)) {
			case ".264", ".h264", ".jsv", ".jvt", ".avc", ".bits", ".26l":
				streams = append(streams, path)
			}

			return nil
		})
	}

	if len(streams) == 0 {
		t.Skipf("no streams under %s", env)
	}

	sort.Strings(streams)

	return streams
}

type traceField struct {
	pos  int
	name string
	val  int64
}

type traceUnit struct {
	kind   string
	fields []traceField
}

var traceLine = regexp.MustCompile(`^\[trace_headers @ 0x[0-9a-f]+\] (.*)$`)

var traceField3 = regexp.MustCompile(`^(\d+)\s+(\S+)\s+[01]+ = (-?\d+)$`)

func ffmpegTrace(t *testing.T, path string) []traceUnit {
	t.Helper()

	cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "trace",
		"-i", path, "-c", "copy", "-bsf:v", "trace_headers", "-f", "null", "-")

	var stderr bytes.Buffer

	cmd.Stderr = &stderr
	_ = cmd.Run()

	var (
		units   []traceUnit
		cur     *traceUnit
		started bool
	)

	s := bufio.NewScanner(&stderr)
	s.Buffer(make([]byte, 0, 1<<20), 1<<24)

	for s.Scan() {
		m := traceLine.FindStringSubmatch(s.Text())
		if m == nil {
			continue
		}

		line := m[1]

		if strings.HasPrefix(line, "Packet:") {
			started = true
			cur = nil

			continue
		}

		if f := traceField3.FindStringSubmatch(line); f != nil {
			if cur == nil {
				continue
			}

			pos, _ := strconv.Atoi(f[1])
			val, _ := strconv.ParseInt(f[3], 10, 64)
			cur.fields = append(cur.fields, traceField{pos: pos, name: strings.ReplaceAll(f[2], "colour", "color"), val: val})

			continue
		}

		switch line {
		case "Sequence Parameter Set", "Picture Parameter Set", "Slice Header":
			if !started {
				cur = nil

				continue
			}

			units = append(units, traceUnit{kind: line})
			cur = &units[len(units)-1]
		default:
			cur = nil
		}
	}

	return units
}

var traceSkip = map[string]bool{
	"forbidden_zero_bit":      true,
	"nal_ref_idc":             true,
	"nal_unit_type":           true,
	"rbsp_stop_one_bit":       true,
	"rbsp_alignment_zero_bit": true,
	"cabac_alignment_one_bit": true,
	"trailing_zero_bits":      true,
	"reserved_zero_2bits":     true,
	"delta_scale":             true,
}

type fields map[string][]int64

func (f fields) add(name string, v int64) { f[name] = append(f[name], v) }

func (f fields) addBool(name string, b bool) { f.add(name, b2i(b)) }

func b2i(b bool) int64 {
	if b {
		return 1
	}

	return 0
}

func spsFields(s *SPS) fields {
	f := fields{}

	f.add("profile_idc", int64(s.ProfileIDC))
	f.add("level_idc", int64(s.LevelIDC))
	f.add("seq_parameter_set_id", int64(s.ID))
	f.add("log2_max_frame_num_minus4", int64(s.Log2MaxFrameNumMinus4))
	f.add("pic_order_cnt_type", int64(s.PicOrderCntType))
	f.add("max_num_ref_frames", int64(s.MaxNumRefFrames))
	f.add("gaps_in_frame_num_allowed_flag", b2i(s.GapsInFrameNumAllowed))
	f.add("pic_width_in_mbs_minus1", int64(s.PicWidthInMbsMinus1))
	f.add("pic_height_in_map_units_minus1", int64(s.PicHeightInMapUnitsMinus1))
	f.add("frame_mbs_only_flag", b2i(s.FrameMbsOnly))
	f.add("direct_8x8_inference_flag", b2i(s.Direct8x8Inference))
	f.add("frame_cropping_flag", b2i(s.FrameCropping))
	f.add("vui_parameters_present_flag", b2i(s.VUIPresent))

	for i := range 6 {
		f.add(fmt.Sprintf("constraint_set%d_flag", i), int64(s.ConstraintSet>>(5-i)&1))
	}

	if highProfile(s.ProfileIDC) {
		f.add("chroma_format_idc", int64(s.ChromaFormatIDC))
		f.add("bit_depth_luma_minus8", int64(s.BitDepthLumaMinus8))
		f.add("bit_depth_chroma_minus8", int64(s.BitDepthChromaMinus8))
		f.addBool("qpprime_y_zero_transform_bypass_flag", s.QpprimeYZeroTransformBypass)
		f.addBool("seq_scaling_matrix_present_flag", s.SeqScalingMatrixPresent)

		if s.SeqScalingMatrixPresent {
			count := 8
			if s.ChromaFormatIDC == 3 {
				count = 12
			}

			for i := range count {
				f.addBool(fmt.Sprintf("seq_scaling_list_present_flag[%d]", i), s.Scaling.present[i])
			}
		}

		if s.ChromaFormatIDC == 3 {
			f.addBool("separate_color_plane_flag", s.SeparateColorPlane)
		}
	}

	switch s.PicOrderCntType {
	case 0:
		f.add("log2_max_pic_order_cnt_lsb_minus4", int64(s.Log2MaxPicOrderCntLsbMinus4))
	case 1:
		f.addBool("delta_pic_order_always_zero_flag", s.DeltaPicOrderAlwaysZero)
		f.add("offset_for_non_ref_pic", int64(s.OffsetForNonRefPic))
		f.add("offset_for_top_to_bottom_field", int64(s.OffsetForTopToBottomField))
		f.add("num_ref_frames_in_pic_order_cnt_cycle", int64(len(s.OffsetForRefFrame)))

		for i, v := range s.OffsetForRefFrame {
			f.add(fmt.Sprintf("offset_for_ref_frame[%d]", i), int64(v))
		}
	}

	if !s.FrameMbsOnly {
		f.addBool("mb_adaptive_frame_field_flag", s.MbAdaptiveFrameField)
	}

	if s.FrameCropping {
		f.add("frame_crop_left_offset", int64(s.CropLeft))
		f.add("frame_crop_right_offset", int64(s.CropRight))
		f.add("frame_crop_top_offset", int64(s.CropTop))
		f.add("frame_crop_bottom_offset", int64(s.CropBottom))
	}

	if s.VUIPresent {
		vuiFields(&s.VUI, f)
	}

	return f
}

func vuiFields(v *vuiParameters, f fields) {
	f.addBool("aspect_ratio_info_present_flag", v.aspectRatioInfoPresent)
	f.addBool("overscan_info_present_flag", v.overscanInfoPresent)
	f.addBool("video_signal_type_present_flag", v.videoSignalTypePresent)
	f.addBool("chroma_loc_info_present_flag", v.chromaLocInfoPresent)
	f.addBool("timing_info_present_flag", v.timingInfoPresent)
	f.addBool("nal_hrd_parameters_present_flag", v.nalHRDPresent)
	f.addBool("vcl_hrd_parameters_present_flag", v.vclHRDPresent)
	f.addBool("pic_struct_present_flag", v.picStructPresent)
	f.addBool("bitstream_restriction_flag", v.bitstreamRestriction)

	if v.aspectRatioInfoPresent {
		f.add("aspect_ratio_idc", int64(v.aspectRatioIDC))

		if v.aspectRatioIDC == 255 {
			f.add("sar_width", int64(v.sarWidth))
			f.add("sar_height", int64(v.sarHeight))
		}
	}

	if v.overscanInfoPresent {
		f.addBool("overscan_appropriate_flag", v.overscanAppropriate)
	}

	if v.videoSignalTypePresent {
		f.add("video_format", int64(v.videoFormat))
		f.addBool("video_full_range_flag", v.videoFullRange)
		f.addBool("color_description_present_flag", v.colorDescriptionPresent)

		if v.colorDescriptionPresent {
			f.add("color_primaries", int64(v.colorPrimaries))
			f.add("transfer_characteristics", int64(v.transferCharacteristics))
			f.add("matrix_coefficients", int64(v.matrixCoefficients))
		}
	}

	if v.chromaLocInfoPresent {
		f.add("chroma_sample_loc_type_top_field", int64(v.chromaSampleLocTypeTop))
		f.add("chroma_sample_loc_type_bottom_field", int64(v.chromaSampleLocTypeBottom))
	}

	if v.timingInfoPresent {
		f.add("num_units_in_tick", int64(v.numUnitsInTick))
		f.add("time_scale", int64(v.timeScale))
		f.addBool("fixed_frame_rate_flag", v.fixedFrameRate)
	}

	if v.nalHRDPresent {
		hrdFields(&v.nalHRD, f)
	}

	if v.vclHRDPresent {
		hrdFields(&v.vclHRD, f)
	}

	if v.nalHRDPresent || v.vclHRDPresent {
		f.addBool("low_delay_hrd_flag", v.lowDelayHRD)
	}

	if v.bitstreamRestriction {
		f.addBool("motion_vectors_over_pic_boundaries_flag", v.motionVectorsOverPicBoundaries)
		f.add("max_bytes_per_pic_denom", int64(v.maxBytesPerPicDenom))
		f.add("max_bits_per_mb_denom", int64(v.maxBitsPerMBDenom))
		f.add("log2_max_mv_length_horizontal", int64(v.log2MaxMVLengthHorizontal))
		f.add("log2_max_mv_length_vertical", int64(v.log2MaxMVLengthVertical))
		f.add("max_num_reorder_frames", int64(v.maxNumReorderFrames))
		f.add("max_dec_frame_buffering", int64(v.maxDecFrameBuffering))
	}
}

func hrdFields(h *hrdParameters, f fields) {
	f.add("cpb_cnt_minus1", int64(h.cpbCntMinus1))
	f.add("bit_rate_scale", int64(h.bitRateScale))
	f.add("cpb_size_scale", int64(h.cpbSizeScale))
	f.add("initial_cpb_removal_delay_length_minus1", int64(h.initialCPBRemovalDelayLengthMinus1))
	f.add("cpb_removal_delay_length_minus1", int64(h.cpbRemovalDelayLengthMinus1))
	f.add("dpb_output_delay_length_minus1", int64(h.dpbOutputDelayLengthMinus1))
	f.add("time_offset_length", int64(h.timeOffsetLength))

	for i := range h.bitRateValueMinus1 {
		f.add(fmt.Sprintf("bit_rate_value_minus1[%d]", i), int64(h.bitRateValueMinus1[i]))
		f.add(fmt.Sprintf("cpb_size_value_minus1[%d]", i), int64(h.cpbSizeValueMinus1[i]))
		f.addBool(fmt.Sprintf("cbr_flag[%d]", i), h.cbrFlag[i])
	}
}

func ppsFields(p *PPS, sps *SPS) fields {
	f := fields{}

	f.add("pic_parameter_set_id", int64(p.ID))
	f.add("seq_parameter_set_id", int64(p.SPSID))
	f.add("entropy_coding_mode_flag", b2i(p.EntropyCodingMode))
	f.add("bottom_field_pic_order_in_frame_present_flag", b2i(p.BottomFieldPicOrderInFramePresent))
	f.add("num_slice_groups_minus1", int64(p.NumSliceGroupsMinus1))
	f.add("num_ref_idx_l0_default_active_minus1", int64(p.NumRefIdxL0DefaultActiveMinus1))
	f.add("num_ref_idx_l1_default_active_minus1", int64(p.NumRefIdxL1DefaultActiveMinus1))
	f.add("weighted_pred_flag", b2i(p.WeightedPred))
	f.add("weighted_bipred_idc", int64(p.WeightedBipredIDC))
	f.add("pic_init_qp_minus26", int64(p.PicInitQpMinus26))
	f.add("pic_init_qs_minus26", int64(p.PicInitQsMinus26))
	f.add("chroma_qp_index_offset", int64(p.ChromaQpIndexOffset))
	f.add("deblocking_filter_control_present_flag", b2i(p.DeblockingFilterControlPresent))
	f.add("constrained_intra_pred_flag", b2i(p.ConstrainedIntraPred))
	f.add("redundant_pic_cnt_present_flag", b2i(p.RedundantPicCntPresent))

	if p.NumSliceGroupsMinus1 > 0 {
		f.add("slice_group_map_type", int64(p.SliceGroupMapType))

		for i, v := range p.RunLengthMinus1 {
			f.add(fmt.Sprintf("run_length_minus1[%d]", i), int64(v))
		}

		for i := range p.TopLeft {
			f.add(fmt.Sprintf("top_left[%d]", i), int64(p.TopLeft[i]))
			f.add(fmt.Sprintf("bottom_right[%d]", i), int64(p.BottomRight[i]))
		}

		if p.SliceGroupMapType >= 3 && p.SliceGroupMapType <= 5 {
			f.addBool("slice_group_change_direction_flag", p.SliceGroupChangeDirection)
			f.add("slice_group_change_rate_minus1", int64(p.SliceGroupChangeRateMinus1))
		}

		if p.SliceGroupMapType == 6 {
			f.add("pic_size_in_map_units_minus1", int64(len(p.SliceGroupID)-1))

			for i, v := range p.SliceGroupID {
				f.add(fmt.Sprintf("slice_group_id[%d]", i), int64(v))
			}
		}
	}

	if p.hasExt {
		f.addBool("transform_8x8_mode_flag", p.Transform8x8Mode)
		f.addBool("pic_scaling_matrix_present_flag", p.PicScalingMatrixPresent)

		if p.PicScalingMatrixPresent {
			count := 6
			if p.Transform8x8Mode {
				if sps != nil && sps.ChromaFormatIDC == 3 {
					count += 6
				} else {
					count += 2
				}
			}

			for i := range count {
				f.addBool(fmt.Sprintf("pic_scaling_list_present_flag[%d]", i), p.Scaling.present[i])
			}
		}

		f.add("second_chroma_qp_index_offset", int64(p.SecondChromaQpIndexOffset))
	}

	return f
}

func sliceFields(h *SliceHeader, s *SPS, p *PPS, nal NALUnit) fields {
	st := int64(h.SliceType)
	if h.AllSameType {
		st += 5
	}

	f := fields{}

	f.add("first_mb_in_slice", int64(h.FirstMbInSlice))
	f.add("slice_type", st)
	f.add("pic_parameter_set_id", int64(h.PPSID))
	f.add("frame_num", int64(h.FrameNum))
	f.add("slice_qp_delta", int64(h.SliceQpDelta))

	if s.SeparateColorPlane {
		f.add("color_plane_id", int64(h.ColorPlaneID))
	}

	if !s.FrameMbsOnly {
		f.addBool("field_pic_flag", h.FieldPic)

		if h.FieldPic {
			f.addBool("bottom_field_flag", h.BottomField)
		}
	}

	idr := nal.Type == NALSliceIDR
	if idr {
		f.add("idr_pic_id", int64(h.IDRPicID))
	}

	switch s.PicOrderCntType {
	case 0:
		f.add("pic_order_cnt_lsb", int64(h.PicOrderCntLsb))

		if p.BottomFieldPicOrderInFramePresent && !h.FieldPic {
			f.add("delta_pic_order_cnt_bottom", int64(h.DeltaPicOrderCntBottom))
		}
	case 1:
		if !s.DeltaPicOrderAlwaysZero {
			f.add("delta_pic_order_cnt[0]", int64(h.DeltaPicOrderCnt[0]))

			if p.BottomFieldPicOrderInFramePresent && !h.FieldPic {
				f.add("delta_pic_order_cnt[1]", int64(h.DeltaPicOrderCnt[1]))
			}
		}
	}

	if p.RedundantPicCntPresent {
		f.add("redundant_pic_cnt", int64(h.RedundantPicCnt))
	}

	if h.SliceType == SliceB {
		f.addBool("direct_spatial_mv_pred_flag", h.DirectSpatialMvPred)
	}

	if h.SliceType.IsInter() {
		f.addBool("num_ref_idx_active_override_flag", h.NumRefIdxActiveOverride)

		if h.NumRefIdxActiveOverride {
			f.add("num_ref_idx_l0_active_minus1", int64(h.NumRefIdxL0ActiveMinus1))

			if h.SliceType == SliceB {
				f.add("num_ref_idx_l1_active_minus1", int64(h.NumRefIdxL1ActiveMinus1))
			}
		}
	}

	if !h.SliceType.IsIntra() {
		modFields(h.RefPicListModL0, "l0", f)
	}

	if h.SliceType == SliceB {
		modFields(h.RefPicListModL1, "l1", f)
	}

	if len(h.WeightL0) > 0 || len(h.WeightL1) > 0 {
		f.add("luma_log2_weight_denom", int64(h.LumaLog2WeightDenom))

		if s.ChromaArrayType() != 0 {
			f.add("chroma_log2_weight_denom", int64(h.ChromaLog2WeightDenom))
		}

		weightFields(h.WeightL0, "l0", s, h, f)
		weightFields(h.WeightL1, "l1", s, h, f)
	}

	if nal.RefIDC != 0 {
		if idr {
			f.addBool("no_output_of_prior_pics_flag", h.NoOutputOfPriorPics)
			f.addBool("long_term_reference_flag", h.LongTermReference)
		} else {
			f.addBool("adaptive_ref_pic_marking_mode_flag", h.AdaptiveRefPicMarking)

			for _, m := range h.MMCO {
				f.add("memory_management_control_operation", int64(m.op))

				switch m.op {
				case 1, 3:
					f.add("difference_of_pic_nums_minus1", int64(m.differenceOfPicNumsMinus1))
				case 2:
					f.add("long_term_pic_num", int64(m.longTermPicNum))
				case 4:
					f.add("max_long_term_frame_idx_plus1", int64(m.maxLongTermFrameIdxPlus1))
				}

				if m.op == 3 || m.op == 6 {
					f.add("long_term_frame_idx", int64(m.longTermFrameIdx))
				}
			}

			if h.AdaptiveRefPicMarking {
				f.add("memory_management_control_operation", 0)
			}
		}
	}

	if p.EntropyCodingMode && !h.SliceType.IsIntra() {
		f.add("cabac_init_idc", int64(h.CabacInitIDC))
	}

	if h.SliceType == SliceSP || h.SliceType == SliceSI {
		if h.SliceType == SliceSP {
			f.addBool("sp_for_switch_flag", h.SpForSwitch)
		}

		f.add("slice_qs_delta", int64(h.SliceQsDelta))
	}

	if p.DeblockingFilterControlPresent {
		f.add("disable_deblocking_filter_idc", int64(h.DisableDeblockingFilterIDC))

		if h.DisableDeblockingFilterIDC != 1 {
			f.add("slice_alpha_c0_offset_div2", int64(h.SliceAlphaC0OffsetDiv2))
			f.add("slice_beta_offset_div2", int64(h.SliceBetaOffsetDiv2))
		}
	}

	if p.NumSliceGroupsMinus1 > 0 && p.SliceGroupMapType >= 3 && p.SliceGroupMapType <= 5 {
		f.add("slice_group_change_cycle", int64(h.SliceGroupChangeCycle))
	}

	return f
}

func modFields(mods []refPicListModification, list string, f fields) {
	f.addBool("ref_pic_list_modification_flag_"+list, len(mods) > 0)

	for _, m := range mods {
		f.add("modification_of_pic_nums_idc", int64(m.idc))

		switch m.idc {
		case 0, 1:
			f.add("abs_diff_pic_num_minus1", int64(m.val))
		case 2:
			f.add("long_term_pic_num", int64(m.val))
		}
	}

	if len(mods) > 0 {
		f.add("modification_of_pic_nums_idc", 3)
	}
}

func weightFields(w []predWeight, list string, s *SPS, h *SliceHeader, f fields) {
	for i := range w {
		luma := w[i].lumaWeight != 1<<h.LumaLog2WeightDenom || w[i].lumaOffset != 0
		f.addBool(fmt.Sprintf("luma_weight_%s_flag[%d]", list, i), luma)

		if luma {
			f.add(fmt.Sprintf("luma_weight_%s[%d]", list, i), int64(w[i].lumaWeight))
			f.add(fmt.Sprintf("luma_offset_%s[%d]", list, i), int64(w[i].lumaOffset))
		}

		if s.ChromaArrayType() == 0 {
			continue
		}

		chroma := w[i].chromaWeight[0] != 1<<h.ChromaLog2WeightDenom ||
			w[i].chromaWeight[1] != 1<<h.ChromaLog2WeightDenom ||
			w[i].chromaOffset[0] != 0 || w[i].chromaOffset[1] != 0

		f.addBool(fmt.Sprintf("chroma_weight_%s_flag[%d]", list, i), chroma)

		if chroma {
			for j := range 2 {
				f.add(fmt.Sprintf("chroma_weight_%s[%d][%d]", list, i, j), int64(w[i].chromaWeight[j]))
				f.add(fmt.Sprintf("chroma_offset_%s[%d][%d]", list, i, j), int64(w[i].chromaOffset[j]))
			}
		}
	}
}

func TestHeadersAgainstFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not on PATH")
	}

	streams := traceStreams(t)

	var (
		compared, units, skipped int
		uncovered                = map[string]int{}
	)

	for _, path := range streams {
		n, u, err := compareStream(t, path, uncovered)
		if err != nil {
			skipped++

			t.Logf("%s: %v", filepath.Base(path), err)

			continue
		}

		compared += n
		units += u
	}

	t.Logf("%d streams, %d units, %d field comparisons, %d streams skipped",
		len(streams)-skipped, units, compared, skipped)

	if len(uncovered) > 0 {
		names := make([]string, 0, len(uncovered))
		for k := range uncovered {
			names = append(names, k)
		}

		sort.Strings(names)

		for _, n := range names {
			t.Errorf("%s: reported by ffmpeg %d times, not parsed here", n, uncovered[n])
		}
	}
}

func compareStream(t *testing.T, path string, uncovered map[string]int) (int, int, error) {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, err
	}

	trace := ffmpegTrace(t, path)
	if len(trace) == 0 {
		return 0, 0, fmt.Errorf("ffmpeg reported no units")
	}

	var (
		spsByID  = map[uint32]*SPS{}
		ppsByID  = map[uint32]*PPS{}
		compared int
		i        int
	)

	for _, nal := range SplitAnnexB(data) {
		if i >= len(trace) {
			break
		}

		var (
			got  fields
			kind string
		)

		switch {
		case nal.Type == NALSPS:
			s, err := ParseSPS(nal.RBSP)
			if err != nil {
				return compared, i, err
			}

			spsByID[s.ID] = s
			got, kind = spsFields(s), "Sequence Parameter Set"
		case nal.Type == NALPPS:
			p, err := ParsePPS(nal.RBSP, spsByID[peekPPSSPSID(nal.RBSP)])
			if err != nil {
				return compared, i, err
			}

			ppsByID[p.ID] = p
			got, kind = ppsFields(p, spsByID[p.SPSID]), "Picture Parameter Set"
		case nal.Type == NALAuxSlice:
			return compared, i, fmt.Errorf("auxiliary coded picture")
		case nal.Type == NALSlice || nal.Type == NALSliceIDR:
			p := ppsByID[peekSlicePPSID(nal.RBSP)]
			if p == nil {
				return compared, i, fmt.Errorf("slice names an unknown picture parameter set")
			}

			s := spsByID[p.SPSID]
			if s == nil {
				return compared, i, fmt.Errorf("picture parameter set names an unknown sequence set")
			}

			h, err := ParseSliceHeader(nal.RBSP, nal, s, p)
			if err != nil {
				return compared, i, err
			}

			got, kind = sliceFields(h, s, p, nal), "Slice Header"
		default:
			continue
		}

		u := trace[i]
		i++

		if u.kind != kind {
			return compared, i, fmt.Errorf("unit %d is %q here and %q in ffmpeg", i, kind, u.kind)
		}

		seen := map[string]int{}

		for _, f := range u.fields {
			if traceSkip[f.name] || strings.HasPrefix(f.name, "delta_scale[") {
				continue
			}

			k := seen[f.name]
			seen[f.name]++

			vals := got[f.name]
			if k >= len(vals) {
				uncovered[f.name]++

				continue
			}

			compared++

			if vals[k] != f.val {
				t.Errorf("%s: %s unit %d: %s[%d] = %d, ffmpeg says %d",
					filepath.Base(path), kind, i, f.name, k, vals[k], f.val)
			}
		}

		for name, vals := range got {
			if n := seen[name]; n != len(vals) {
				t.Errorf("%s: %s unit %d: %s parsed %d times, ffmpeg reports %d",
					filepath.Base(path), kind, i, name, len(vals), n)
			}
		}
	}

	return compared, i, nil
}

func peekPPSSPSID(rbsp []byte) uint32 {
	var c getBits

	c.init(rbsp)
	c.ue()

	return c.ue()
}

func peekSlicePPSID(rbsp []byte) uint32 {
	var c getBits

	c.init(rbsp)
	c.ue()
	c.ue()

	return c.ue()
}

func FuzzHeaders(f *testing.F) {
	data, err := os.ReadFile(filepath.Join("testdata", "p_cabac.264"))
	if err != nil {
		f.Fatal(err)
	}

	var (
		sps *SPS
		pps *PPS
	)

	for _, n := range SplitAnnexB(data) {
		switch n.Type {
		case NALSPS:
			if sps, err = ParseSPS(n.RBSP); err != nil {
				f.Fatal(err)
			}
		case NALPPS:
			if pps, err = ParsePPS(n.RBSP, sps); err != nil {
				f.Fatal(err)
			}
		}

		f.Add(n.RBSP)
	}

	f.Fuzz(func(t *testing.T, rbsp []byte) {
		ParseSPS(rbsp)
		ParsePPS(rbsp, sps)

		for _, nal := range []NALUnit{{Type: NALSlice, RefIDC: 1}, {Type: NALSliceIDR, RefIDC: 3}, {Type: NALSlice}} {
			ParseSliceHeader(rbsp, nal, sps, pps)
		}
	})
}

func TestSliceGroupMapNeedsItsBits(t *testing.T) {
	var w bitWriter

	w.ue(0)
	w.ue(0)
	w.bits(0, 2)
	w.ue(1)
	w.ue(6)
	w.ue(1 << 22)
	w.stop()

	if _, err := ParsePPS(w.buf, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a slice group map without its entries: %v", err)
	}

	var m0, m1 runtime.MemStats

	runtime.ReadMemStats(&m0)

	for range 16 {
		ParsePPS(w.buf, nil)
	}

	runtime.ReadMemStats(&m1)

	if grown := m1.TotalAlloc - m0.TotalAlloc; grown > 1<<20 {
		t.Fatalf("%d bytes allocated for 16 truncated parameter sets", grown)
	}
}

func TestColor(t *testing.T) {
	cases := []struct {
		name string
		want Color
	}{
		{"color_full_709.264", Color{FullRange: true, Primaries: 5, Transfer: 6, Matrix: 1}},
		{"p_cabac.264", Color{Primaries: 2, Transfer: 2, Matrix: 2}},
	}

	for _, c := range cases {
		data, err := os.ReadFile(filepath.Join("testdata", c.name))
		if err != nil {
			t.Fatal(err)
		}

		d := Decoder{Threads: 1}

		var pics []*Picture

		for _, n := range SplitAnnexB(data) {
			if n.Type == NALSPS {
				s, err := ParseSPS(n.RBSP)
				if err != nil {
					t.Fatal(err)
				}

				if got := s.Color(); got != c.want {
					t.Errorf("%s: sequence color %+v, want %+v", c.name, got, c.want)
				}
			}

			out, err := d.DecodeNAL(n)
			if err != nil {
				t.Fatal(err)
			}

			pics = append(pics, out...)
		}

		pics = append(pics, d.Flush()...)

		if len(pics) == 0 {
			t.Fatalf("%s: no pictures", c.name)
		}

		for _, p := range pics {
			if p.Color != c.want {
				t.Errorf("%s: picture color %+v, want %+v", c.name, p.Color, c.want)
			}
		}
	}
}

func TestMaxDecFrameBuffering(t *testing.T) {
	size := func(level uint8, w, h uint32) *SPS {
		return &SPS{ProfileIDC: 100, LevelIDC: level, PicWidthInMbsMinus1: w/16 - 1, PicHeightInMapUnitsMinus1: (h+15)/16 - 1, FrameMbsOnly: true}
	}

	vui := size(40, 1920, 1080)
	vui.VUIPresent = true
	vui.VUI.bitstreamRestriction = true
	vui.VUI.maxDecFrameBuffering = 3

	oneB := size(11, 176, 144)
	oneB.ProfileIDC, oneB.ConstraintSet = 66, 0x10

	cases := []struct {
		name string
		s    *SPS
		want int
	}{
		{"vui", vui, 3},
		{"1080p level 4", size(40, 1920, 1080), 4},
		{"2160p level 5.1", size(51, 3840, 2160), 5},
		{"cif level 3", size(30, 352, 288), 16},
		{"qcif level 1b", oneB, 4},
		{"qcif level 1.1", size(11, 176, 144), 9},
		{"unknown level", size(99, 1920, 1080), 16},
	}

	for _, c := range cases {
		if got := c.s.MaxDecFrameBuffering(); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}

func TestSARAndFrameDuration(t *testing.T) {
	cases := []struct {
		name     string
		w, h     int
		duration time.Duration
	}{
		{"sar_40_33.264", 40, 33, 33366666},
		{"sar_7_5.264", 7, 5, 40 * time.Millisecond},
		{"p_cabac.264", 1, 1, 40 * time.Millisecond},
		{"grid_cabac.264", 0, 0, 0},
	}

	for _, c := range cases {
		data, err := os.ReadFile(filepath.Join("testdata", c.name))
		if err != nil {
			t.Fatal(err)
		}

		d := Decoder{Threads: 1}

		var pics []*Picture

		for _, n := range SplitAnnexB(data) {
			if n.Type == NALSPS {
				s, err := ParseSPS(n.RBSP)
				if err != nil {
					t.Fatal(err)
				}

				if w, h := s.SAR(); w != c.w || h != c.h {
					t.Errorf("%s: SAR %d:%d, want %d:%d", c.name, w, h, c.w, c.h)
				}

				if got := s.FrameDuration(); got != c.duration {
					t.Errorf("%s: frame duration %v, want %v", c.name, got, c.duration)
				}
			}

			out, err := d.DecodeNAL(n)
			if err != nil {
				t.Fatal(err)
			}

			pics = append(pics, out...)
		}

		for _, p := range append(pics, d.Flush()...) {
			if p.SARWidth != c.w || p.SARHeight != c.h {
				t.Errorf("%s: picture SAR %d:%d, want %d:%d", c.name, p.SARWidth, p.SARHeight, c.w, c.h)
			}
		}
	}

	table := [17][2]int{
		{0, 0}, {1, 1}, {12, 11}, {10, 11}, {16, 11}, {40, 33}, {24, 11}, {20, 11}, {32, 11},
		{80, 33}, {18, 11}, {15, 11}, {64, 33}, {160, 99}, {4, 3}, {3, 2}, {2, 1},
	}

	for idc, want := range table {
		s := &SPS{VUIPresent: true}
		s.VUI.aspectRatioInfoPresent = true
		s.VUI.aspectRatioIDC = uint8(idc)

		if w, h := s.SAR(); w != want[0] || h != want[1] {
			t.Errorf("aspect_ratio_idc %d: %d:%d, want %d:%d", idc, w, h, want[0], want[1])
		}
	}

	for _, idc := range []uint8{17, 254} {
		s := &SPS{VUIPresent: true}
		s.VUI.aspectRatioInfoPresent = true
		s.VUI.aspectRatioIDC = idc

		if w, h := s.SAR(); w != 0 || h != 0 {
			t.Errorf("reserved aspect_ratio_idc %d: %d:%d, want 0:0", idc, w, h)
		}
	}
}
