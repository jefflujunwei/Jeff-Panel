<script setup lang="ts">
import { computed } from 'vue'

let instanceSeq = 0

const props = withDefaults(defineProps<{
  size?: number | string
  ariaLabel?: string
}>(), {
  size: 48,
  ariaLabel: '爱茉莉',
})

const uid = `jm-logo-${++instanceSeq}`
const sizeValue = computed(() => (typeof props.size === 'number' ? `${props.size}` : props.size))
</script>

<template>
  <svg
    viewBox="0 0 512 512"
    :width="sizeValue"
    :height="sizeValue"
    fill="none"
    role="img"
    :aria-label="ariaLabel"
  >
    <defs>
      <clipPath :id="`${uid}-nw`"><circle cx="178" cy="178" r="98" /></clipPath>
      <clipPath :id="`${uid}-ne`"><circle cx="334" cy="178" r="98" /></clipPath>
      <clipPath :id="`${uid}-sw`"><circle cx="178" cy="334" r="98" /></clipPath>
      <clipPath :id="`${uid}-se`"><circle cx="334" cy="334" r="98" /></clipPath>
    </defs>
    <polygon points="256,24 140,140 256,256" fill="#083B2D" />
    <polygon points="256,24 372,140 256,256" fill="#0E8B67" />
    <polygon points="488,256 372,140 256,256" fill="#0B7B5C" />
    <polygon points="488,256 372,372 256,256" fill="#23CA88" />
    <polygon points="256,488 140,372 256,256" fill="#129E71" />
    <polygon points="256,488 372,372 256,256" fill="#46E2A5" />
    <polygon points="24,256 140,140 256,256" fill="#0D5641" />
    <polygon points="24,256 140,372 256,256" fill="#0E8B67" />
    <g :clip-path="`url(#${uid}-nw)`">
      <circle cx="178" cy="178" r="98" fill="#0A4535" />
      <polygon points="60,296 296,60 296,296" fill="#0F5A45" />
    </g>
    <g :clip-path="`url(#${uid}-ne)`">
      <circle cx="334" cy="178" r="98" fill="#1CC086" />
      <polygon points="216,296 452,60 452,296" fill="#0E8B67" />
    </g>
    <g :clip-path="`url(#${uid}-sw)`">
      <circle cx="178" cy="334" r="98" fill="#19BE83" />
      <polygon points="60,452 296,216 296,452" fill="#28D393" />
    </g>
    <g :clip-path="`url(#${uid}-se)`">
      <circle cx="334" cy="334" r="98" fill="#52E5AC" />
      <polygon points="216,452 452,216 452,452" fill="#6CF2BE" />
    </g>
    <path d="M256 256 C204 218 208 152 256 112 C304 152 308 218 256 256 Z" fill="#FFFFFF" />
    <path d="M256 256 C294 204 360 208 400 256 C360 304 294 308 256 256 Z" fill="#FFFFFF" />
    <path d="M256 256 C308 294 304 360 256 400 C208 360 204 294 256 256 Z" fill="#FFFFFF" />
    <path d="M256 256 C218 308 152 304 112 256 C152 208 218 204 256 256 Z" fill="#FFFFFF" />
    <circle cx="256" cy="256" r="22" fill="#4CE3A9" />
  </svg>
</template>
