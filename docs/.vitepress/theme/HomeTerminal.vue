<!-- Illustrative session shown in the home page hero. -->
<template>
  <div class="sy-terminal" role="img" aria-label="Example terminal session: add a consignment, check status, apply versions">
    <header>~/acme-monorepo</header>
    <pre><span class="p">$</span> shipyard add -p api -t minor -s "Add batch endpoint"
<span class="ok">✓</span> Created consignment

<span class="p">$</span> shipyard status
  <span class="w">api</span>   1.4.2 → <span class="v">1.5.0</span>  minor
  <span class="w">web</span>   2.0.1 → <span class="v">2.1.0</span>  linked to api

<span class="p">$</span> shipyard version
<span class="ok">✓</span> Updated versions and changelogs
<span class="ok">✓</span> Tagged api/v1.5.0, web/v2.1.0</pre>
  </div>
</template>
