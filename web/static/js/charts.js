// Draws the dashboard charts from the JSON the server embedded in the page.
(function () {
  const read = (id) => { const s = document.getElementById(id); return s && JSON.parse(s.textContent); };
  const font = { fontFamily: 'Inter, system-ui, sans-serif', fontSize: 12, color: '#18181b' };
  const charts = [];

  const sk = read("sankey-data");
  if (sk) {
    const colour = Object.fromEntries(sk.nodes.map((n) => [n.name, n.colour]));
    // margins sized to the longest label on each side, so the bands get the rest of the width
    const ctx = document.createElement("canvas").getContext("2d");
    ctx.font = `${font.fontSize}px ${font.fontFamily}`;
    const widest = (side) => Math.max(0, ...sk.nodes.filter((n) => n.side === side).map((n) => ctx.measureText(n.label).width));
    const c = echarts.init(document.getElementById("sankey"));
    c.setOption({
      animation: false,
      series: [{
        type: "sankey", left: Math.ceil(widest("left")) + 16, right: Math.ceil(widest("right")) + 16, top: 30, bottom: 10, nodeWidth: 10, nodeGap: 20,
        nodeAlign: "justify", layoutIterations: 0, draggable: false, emphasis: { focus: "adjacency" },
        lineStyle: { opacity: 0.45, curveness: 0.5 },
        label: font,
        data: sk.nodes.map((n) => ({
          name: n.name, itemStyle: { color: n.colour },
          label: { formatter: n.label, position: n.side === "left" ? "left" : n.side === "middle" ? "top" : "right", ...font },
        })),
        links: sk.links.map((l) => ({ ...l, lineStyle: { color: colour[l.source === "Income" ? l.target : l.source] } })),
      }],
    });
    charts.push(c);
  }

  const nw = read("nw-data");
  if (nw) {
    // paise -> Indian short form (₹1.2 L, ₹3.0 Cr); full ₹ with lakh grouping for the tooltip
    const short = (p) => {
      const r = Math.abs(p) / 100, s = p < 0 ? "−" : "";
      if (r >= 1e7) return s + "₹" + (r / 1e7).toFixed(1) + " Cr";
      if (r >= 1e5) return s + "₹" + (r / 1e5).toFixed(1) + " L";
      return s + "₹" + Math.round(r).toLocaleString("en-IN");
    };
    const full = (p) => (p < 0 ? "−" : "") + "₹" + Math.round(Math.abs(p) / 100).toLocaleString("en-IN");
    const muted = { ...font, color: "#71717a", fontSize: 11 };
    const css = (v) => getComputedStyle(document.documentElement).getPropertyValue(v).trim();
    const c = echarts.init(document.getElementById("nwchart"));
    c.setOption({
      animation: false,
      grid: { left: 8, right: 16, top: 8, bottom: 32, containLabel: true },
      legend: { bottom: 0, icon: "roundRect", itemWidth: 14, itemHeight: 3, textStyle: muted },
      xAxis: { type: "category", data: nw.labels, boundaryGap: false, axisTick: { show: false },
               axisLabel: { ...muted, interval: (i) => i === 0 || i === nw.labels.length - 1, alignMinLabel: "left", alignMaxLabel: "right" } },
      yAxis: { type: "value", scale: true, splitNumber: 3, axisLabel: { ...muted, formatter: short },
               splitLine: { lineStyle: { color: "#e4e4e7" } } },
      tooltip: { trigger: "axis", textStyle: font, valueFormatter: full },
      series: [
        ["Assets", nw.assets, css("--income")], ["Liabilities", nw.liabilities, css("--spending")], ["Net worth", nw.values, css("--accent")],
      ].map(([name, data, color]) => ({ name, type: "line", data, symbol: "none", lineStyle: { width: 2.5, color }, itemStyle: { color } })),
    });
    charts.push(c);
  }
  window.addEventListener("resize", () => charts.forEach((c) => c.resize()));
})();
