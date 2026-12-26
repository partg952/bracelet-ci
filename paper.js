/* torn edges, copy buttons, reveal */
(function(){
  'use strict';

  var tearCount = 0;
  function rnd(a,b){return a+Math.random()*(b-a)}

  function buildTear(el){
    var w = Math.round(el.clientWidth || el.getBoundingClientRect().width);
    var h = Math.round(el.clientHeight) || 30;
    if(!w || w < 40) return;
    var coarse = el.classList.contains('coarse');
    var k = coarse ? (w > 900 ? 1.55 : 1.15) : 1;
    function yc(v){ return coarse ? Math.max(v, h*.44) : v; }
    var pts=[], x=0, gid='';
    pts.push([0, yc(h*rnd(.34,.52))]);
    while(x < w){
      var r = Math.random();
      if(r < .14){
        var flat = h*rnd(.28,.72), len = rnd(14,38)*k;
        pts.push([Math.min(w,x+len*.45), yc(flat + rnd(-1.5,1.5))]);
        pts.push([Math.min(w,x+len), yc(flat + rnd(-2.5,2.5))]);
        x = Math.min(w, x + len);
      } else if(r < .26){
        x = Math.min(w, x + rnd(6,14)*k);
        pts.push([x, yc(h*rnd(.72,.98))]);
      } else {
        x = Math.min(w, x + rnd(5,15)*k);
        pts.push([x, yc(h*rnd(.22,.78))]);
      }
    }
    var last = pts[pts.length-1];
    var d = 'M0,0 L'+w+',0 L'+w+','+last[1].toFixed(1)+' ';
    for(var i=pts.length-1;i>=0;i--) d += 'L'+pts[i][0].toFixed(1)+','+pts[i][1].toFixed(1)+' ';
    d += 'Z';
    var edge = 'M'+pts[0][0].toFixed(1)+','+pts[0][1].toFixed(1)+' ';
    for(var j=1;j<pts.length;j++) edge += 'L'+pts[j][0].toFixed(1)+','+pts[j][1].toFixed(1)+' ';
    var grain = el.classList.contains('grain-fill');
    var defs = '';
    if(grain){
      gid = 'tg'+(++tearCount);
      defs = '<defs><pattern id="'+gid+'" patternUnits="userSpaceOnUse" width="440" height="440">'+
        '<image href="grain.png" width="440" height="440"/></pattern></defs>';
    }
    el.innerHTML = '<svg viewBox="0 0 '+w+' '+h+'" width="'+w+'" height="'+h+'" preserveAspectRatio="none" aria-hidden="true">'+
      defs+
      '<path d="'+d+'" fill="currentColor"/>'+
      (grain ? '<path d="'+d+'" fill="url(#'+gid+')"/>' : '')+
      '<path class="edge" d="'+edge+'"/></svg>';
  }

  function buildTears(){
    var tears = document.querySelectorAll('.tear');
    for(var i=0;i<tears.length;i++) buildTear(tears[i]);
  }

  buildTears();
  var t;
  window.addEventListener('resize', function(){ clearTimeout(t); t=setTimeout(buildTears, 180); });
  window.addEventListener('load', buildTears);
  if(document.fonts && document.fonts.ready) document.fonts.ready.then(buildTears);

  /* copy: every .copy button copies the nearest [data-cmd] */
  var buttons = document.querySelectorAll('.copy');
  Array.prototype.forEach.call(buttons, function(b){
    var scope = b.closest('.buildblock, .cmdwrap') || b.closest('section, .doc') || document;
    var c = scope.querySelector('[data-cmd]');
    if(!c) return;
    b.addEventListener('click', function(){
      var text = c.getAttribute('data-cmd'), label = b.getAttribute('data-label') || b.textContent;
      function done(txt){ b.textContent = txt; b.classList.add('done');
        setTimeout(function(){ b.textContent = label; b.classList.remove('done') }, 1800) }
      function fallback(){
        var ta = document.createElement('textarea');
        ta.value = text; ta.setAttribute('readonly','');
        ta.style.position='absolute'; ta.style.left='-9999px';
        document.body.appendChild(ta); ta.select();
        var ok=false; try{ ok = document.execCommand('copy') }catch(e){}
        document.body.removeChild(ta);
        done(ok ? 'Copied' : 'Select, then copy');
      }
      if(navigator.clipboard && navigator.clipboard.writeText){
        navigator.clipboard.writeText(text).then(function(){ done('Copied') }, fallback);
      } else fallback();
    });
  });

  /* reveal */
  var els = document.querySelectorAll('.reveal');
  if(!('IntersectionObserver' in window) || matchMedia('(prefers-reduced-motion: reduce)').matches){
    Array.prototype.forEach.call(els, function(e){ e.classList.add('in') });
  } else {
    var io = new IntersectionObserver(function(entries){
      entries.forEach(function(en){ if(en.isIntersecting){ en.target.classList.add('in'); io.unobserve(en.target) } });
    }, {threshold:.1, rootMargin:'0px 0px -30px 0px'});
    Array.prototype.forEach.call(els, function(e){ io.observe(e) });
  }
})();
