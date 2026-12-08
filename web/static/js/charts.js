// Draws the dashboard charts from the JSON the server embedded in the page.
(function () {
  const read = (id) => { const s = document.getElementById(id); return s && JSON.parse(s.textContent); };
  const font = { fontFamily: '"JetBrains Mono", monospace', fontSize: 12, color: '#1d1b18' };
  const charts = [];

  const sk = read("sankey-data");
  if (sk) {
    const colour = Object.fromEntries(sk.nodes.map((n) => [n.name, n.colour]));
    const c = echarts.init(document.getElementById("sankey"));
    c.setOption({
      animation: false,
      series: [{
        type: "sankey", left: 270, right: 270, top: 30, bottom: 10, nodeWidth: 10, nodeGap: 8,
        nodeAlign: "justify", layoutIterations: 0, draggable: false, emphasis: { focus: "adjacency" },
        lineStyle: { opacity: 0.45, curveness: 0.5 },
        label: font,
        data: sk.nodes.map((n) => ({
          name: n.name, itemStyle: { color: n.colour, borderColor: "#1d1b18" },
          label: { formatter: n.label, position: n.side === "left" ? "left" : n.side === "middle" ? "top" : "right", ...font },
        })),
        links: sk.links.map((l) => ({ ...l, lineStyle: { color: colour[l.source === "Income" ? l.target : l.source] } })),
      }],
    });
    charts.push(c);
  }

  const nw = read("nw-data");
  if (nw) {
    const c = echarts.init(document.getElementById("nwchart"));
    c.setOption({
      animation: false,
      grid: { left: 0, right: 0, top: 8, bottom: 0 },
      xAxis: { type: "category", data: nw.labels, show: false, boundaryGap: false },
      yAxis: { type: "value", show: false, scale: true },
      tooltip: { trigger: "axis", textStyle: font },
      series: [{ type: "line", data: nw.values, symbol: "none", lineStyle: { width: 2.5, color: "#b2d491" },
                 areaStyle: { color: "#b2d491", opacity: 0.2 } }],
    });
    charts.push(c);
  }
  window.addEventListener("resize", () => charts.forEach((c) => c.resize()));
})();
