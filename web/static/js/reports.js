// Draws the Reports charts from the JSON the server embedded, and submits the account picker on change.
(function () {
  const read = (id) => { const s = document.getElementById(id); return s && JSON.parse(s.textContent); };
  const font = { fontFamily: '"JetBrains Mono", monospace', fontSize: 11, color: "#1d1b18" };
  const lakh = (v) => (v === 0 ? "₹0" : "₹" + v / 1e7 + "L");

  const bars = read("bars-data");
  if (bars) {
    const c = echarts.init(document.getElementById("bars"));
    c.setOption({
      animation: false, textStyle: font,
      grid: { left: 50, right: 10, top: 10, bottom: 24 },
      tooltip: { trigger: "axis", valueFormatter: (v) => "₹" + Math.round(v / 100).toLocaleString("en-IN") },
      xAxis: { type: "category", data: bars.labels, axisLine: { lineStyle: { color: "#1d1b18" } } },
      yAxis: { type: "value", min: 0, max: bars.max, interval: bars.interval, axisLabel: { formatter: lakh },
               splitLine: { lineStyle: { type: "dashed", color: "#ddd3c5" } } },
      series: bars.series.map((s) => ({ type: "bar", name: s.name, data: s.data, barMaxWidth: 24,
        itemStyle: { color: s.colour, borderColor: "#1d1b18", borderWidth: 1.2, borderRadius: [3, 3, 0, 0] } })),
    });
    window.addEventListener("resize", () => c.resize());
  }

  const line = read("line-data");
  if (line) {
    const c = echarts.init(document.getElementById("line"));
    c.setOption({
      animation: false, textStyle: font,
      grid: { left: 70, right: 20, top: 14, bottom: 24 },
      tooltip: { trigger: "axis", valueFormatter: (v) => "₹" + Math.round(v / 100).toLocaleString("en-IN") },
      xAxis: { type: "category", data: line.labels, boundaryGap: false },
      yAxis: { type: "value", scale: true, axisLabel: { formatter: (v) => "₹" + Math.round(v / 100).toLocaleString("en-IN") },
               splitLine: { lineStyle: { type: "dashed", color: "#ddd3c5" } } },
      series: [{ type: "line", data: line.values, symbolSize: 9, lineStyle: { width: 2.5, color: "#1d1b18" },
                 itemStyle: { color: "#b2d491", borderColor: "#1d1b18", borderWidth: 1.5 } }],
    });
    window.addEventListener("resize", () => c.resize());
  }

  document.addEventListener("change", (e) => { if (e.target.matches("[data-autosubmit]")) e.target.form.submit(); });
})();
