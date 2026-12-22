package main

import (
	"syscall"
	"testing"
	"unsafe"
)

// Sizes and offsets reported by MSVC for Windows SDK 10.0.26100 and the AMD FSR
// SDK 2.4 headers. A mismatch would corrupt native calls silently.
func TestNativeLayouts(t *testing.T) {
	var (
		graphics  graphicsDesc
		adapter   adapterDesc
		mode      deviceMode
		upscale   amdUpscaleDispatch
		configure amdConfigure
		prepare   amdPrepare
		generate  amdGenerateFrame
		location  textureLocation
		tracing   traceProperties
		source    traceSource
		event     traceEvent
	)
	for name, pair := range map[string][2]uintptr{
		"D3D12_COMMAND_QUEUE_DESC":                {unsafe.Sizeof(queueDesc{}), 16},
		"D3D12_DESCRIPTOR_HEAP_DESC":              {unsafe.Sizeof(descriptorHeapDesc{}), 16},
		"D3D12_HEAP_PROPERTIES":                   {unsafe.Sizeof(heapProperties{}), 20},
		"D3D12_RESOURCE_DESC":                     {unsafe.Sizeof(resourceDesc{}), 56},
		"D3D12_RESOURCE_DESC.Format":              {unsafe.Offsetof(resourceDesc{}.format), 32},
		"D3D12_RESOURCE_BARRIER":                  {unsafe.Sizeof(barrier{}), 32},
		"D3D12_COMPUTE_PIPELINE_STATE_DESC":       {unsafe.Sizeof(computeDesc{}), 56},
		"D3D12_GRAPHICS_PIPELINE_STATE_DESC":      {unsafe.Sizeof(graphics), 656},
		"D3D12 blend":                             {unsafe.Offsetof(graphics.blend), 120},
		"D3D12 sample mask":                       {unsafe.Offsetof(graphics.sampleMask), 448},
		"D3D12 rasterizer":                        {unsafe.Offsetof(graphics.raster), 452},
		"D3D12 depth":                             {unsafe.Offsetof(graphics.depth), 496},
		"D3D12 input layout":                      {unsafe.Offsetof(graphics.input), 552},
		"D3D12 topology":                          {unsafe.Offsetof(graphics.topology), 572},
		"D3D12 target formats":                    {unsafe.Offsetof(graphics.formats), 580},
		"D3D12 sample":                            {unsafe.Offsetof(graphics.sample), 616},
		"D3D12_RENDER_TARGET_BLEND_DESC":          {unsafe.Sizeof(blendTarget{}), 40},
		"D3D12_QUERY_HEAP_DESC":                   {unsafe.Sizeof(queryHeapDesc{}), 12},
		"D3D12_TEXTURE_COPY_LOCATION":             {unsafe.Sizeof(location), 48},
		"D3D12 placed footprint":                  {unsafe.Offsetof(location.offset), 16},
		"D3D11_TEXTURE2D_DESC":                    {unsafe.Sizeof(texture11Desc{}), 44},
		"D3D11_BOX":                               {unsafe.Sizeof(box{}), 24},
		"DXGI_SWAP_CHAIN_DESC1":                   {unsafe.Sizeof(swapChainDesc{}), 48},
		"DXGI_FRAME_STATISTICS":                   {unsafe.Sizeof(frameStatistics{}), 32},
		"DXGI_ADAPTER_DESC1":                      {unsafe.Sizeof(adapter), 312},
		"DXGI adapter LUID":                       {unsafe.Offsetof(adapter.luid), 296},
		"DEVMODEW":                                {unsafe.Sizeof(mode), 220},
		"DEVMODEW width":                          {unsafe.Offsetof(mode.width), 172},
		"DEVMODEW refresh":                        {unsafe.Offsetof(mode.refresh), 184},
		"WNDCLASSW":                               {unsafe.Sizeof(windowClass{}), 72},
		"MSG":                                     {unsafe.Sizeof(message{}), 48},
		"EVENT_TRACE_PROPERTIES clock":            {unsafe.Offsetof(tracing.clock), 40},
		"EVENT_TRACE_PROPERTIES flags":            {unsafe.Offsetof(tracing.flags), 44},
		"EVENT_TRACE_PROPERTIES mode":             {unsafe.Offsetof(tracing.mode), 64},
		"EVENT_TRACE_PROPERTIES flush":            {unsafe.Offsetof(tracing.flush), 68},
		"EVENT_TRACE_PROPERTIES file":             {unsafe.Offsetof(tracing.fileOffset), 112},
		"EVENT_TRACE_PROPERTIES name":             {unsafe.Offsetof(tracing.nameOffset), 116},
		"EVENT_TRACE_PROPERTIES":                  {unsafe.Offsetof(tracing.name), 120},
		"EVENT_TRACE_LOGFILEW":                    {unsafe.Sizeof(source), 448},
		"EVENT_TRACE_LOGFILEW mode":               {unsafe.Offsetof(source.mode), 28},
		"EVENT_TRACE_LOGFILEW callback":           {unsafe.Offsetof(source.record), 424},
		"EVENT_RECORD":                            {unsafe.Sizeof(event), 112},
		"EVENT_RECORD time":                       {unsafe.Offsetof(event.time), 16},
		"EVENT_RECORD id":                         {unsafe.Offsetof(event.id), 40},
		"EVENT_RECORD length":                     {unsafe.Offsetof(event.length), 86},
		"EVENT_RECORD data":                       {unsafe.Offsetof(event.data), 96},
		"ENABLE_TRACE_PARAMETERS":                 {unsafe.Sizeof(traceParameters{}), 48},
		"EVENT_FILTER_DESCRIPTOR":                 {unsafe.Sizeof(traceFilter{}), 16},
		"PROCESSENTRY32W":                         {unsafe.Sizeof(syscall.ProcessEntry32{}), 568},
		"FfxApiResource":                          {unsafe.Sizeof(amdResource{}), 48},
		"ffxCreateContextDescUpscale":             {unsafe.Sizeof(amdUpscale{}), 48},
		"ffxDispatchDescUpscale":                  {unsafe.Sizeof(upscale), 432},
		"upscale output":                          {unsafe.Offsetof(upscale.output), 312},
		"upscale reset":                           {unsafe.Offsetof(upscale.reset), 408},
		"upscale flags":                           {unsafe.Offsetof(upscale.flags), 428},
		"ffxCreateContextDescFrameGeneration":     {unsafe.Sizeof(amdGenerate{}), 40},
		"ffxConfigureDescFrameGeneration":         {unsafe.Sizeof(configure), 144},
		"configure flags":                         {unsafe.Offsetof(configure.flags), 112},
		"configure frame":                         {unsafe.Offsetof(configure.frame), 136},
		"ffxDispatchDescFrameGenerationPrepareV2": {unsafe.Sizeof(prepare), 232},
		"prepare reset":                           {unsafe.Offsetof(prepare.reset), 68},
		"prepare depth":                           {unsafe.Offsetof(prepare.depth), 88},
		"prepare camera":                          {unsafe.Offsetof(prepare.position), 184},
		"ffxDispatchDescFrameGeneration":          {unsafe.Sizeof(generate), 312},
		"generate count":                          {unsafe.Offsetof(generate.count), 264},
		"generate transfer":                       {unsafe.Offsetof(generate.transfer), 272},
		"generate area":                           {unsafe.Offsetof(generate.area), 284},
		"generate frame":                          {unsafe.Offsetof(generate.frame), 304},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s: %d, want %d", name, pair[0], pair[1])
		}
	}
}
