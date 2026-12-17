import{c as l,a as c,b as r,g as n}from"./index-fPoLJ1L5.js";/**
 * @license lucide-react v0.468.0 - ISC
 *
 * This source code is licensed under the ISC license.
 * See the LICENSE file in the root directory of this source tree.
 */const u=l("Download",[["path",{d:"M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4",key:"ih7n3h"}],["polyline",{points:"7 10 12 15 17 10",key:"2ggqvy"}],["line",{x1:"12",x2:"12",y1:"15",y2:"3",key:"1vk2je"}]]);function d(){const{t:a}=c(),e=r();return async(t,i)=>{const s=await n.saveFile(t,i);if(s.canceled)return!1;if(s.path){const o=s.path;e.ok(a("save.saved",{path:o}),{action:{label:a("save.reveal"),run:()=>void n.revealFile(o).catch(e.fail)}})}else e.ok(a("save.downloaded",{file:t}));return!0}}export{u as D,d as u};
