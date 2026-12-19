<template>
  <figure id="overview" class="sy-overview">
    <video
      aria-label="Shipyard overview, from pull request to release"
      controls
      playsinline
      preload="none"
      width="1920"
      height="1080"
      poster="/shipyard.jpg"
      src="/shipyard.mp4"
    >
      <track kind="captions" label="English" srclang="en" src="/shipyard.vtt" />
    </video>
    <figcaption>Shipyard overview · 1:26</figcaption>
  </figure>
</template>

<style scoped>
.sy-overview {
  width: 100%;
  max-width: 576px;
  margin: 0 auto;
  scroll-margin-top: calc(var(--vp-nav-height) + 16px);
}

video {
  display: block;
  width: 100%;
  height: auto;
  border-radius: 14px;
  background: #060e19;
}

figcaption {
  margin-top: 10px;
  color: #c9d4e3;
  font-size: 14px;
}

</style>
