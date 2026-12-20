// A generic function and class used with more than a hundred types, as a
// framework's handler runtime is, once for each handler.
class Box<T> {
  constructor(readonly value: T) {}
  get(): T {
    return this.value
  }
}

function run<I, O>(input: I, handle: (input: I) => O): Box<O> {
  return new Box(handle(input))
}

interface In0 { n0: number }
interface Out0 { v0: number }
interface In1 { n1: number }
interface Out1 { v1: number }
interface In2 { n2: number }
interface Out2 { v2: number }
interface In3 { n3: number }
interface Out3 { v3: number }
interface In4 { n4: number }
interface Out4 { v4: number }
interface In5 { n5: number }
interface Out5 { v5: number }
interface In6 { n6: number }
interface Out6 { v6: number }
interface In7 { n7: number }
interface Out7 { v7: number }
interface In8 { n8: number }
interface Out8 { v8: number }
interface In9 { n9: number }
interface Out9 { v9: number }
interface In10 { n10: number }
interface Out10 { v10: number }
interface In11 { n11: number }
interface Out11 { v11: number }
interface In12 { n12: number }
interface Out12 { v12: number }
interface In13 { n13: number }
interface Out13 { v13: number }
interface In14 { n14: number }
interface Out14 { v14: number }
interface In15 { n15: number }
interface Out15 { v15: number }
interface In16 { n16: number }
interface Out16 { v16: number }
interface In17 { n17: number }
interface Out17 { v17: number }
interface In18 { n18: number }
interface Out18 { v18: number }
interface In19 { n19: number }
interface Out19 { v19: number }
interface In20 { n20: number }
interface Out20 { v20: number }
interface In21 { n21: number }
interface Out21 { v21: number }
interface In22 { n22: number }
interface Out22 { v22: number }
interface In23 { n23: number }
interface Out23 { v23: number }
interface In24 { n24: number }
interface Out24 { v24: number }
interface In25 { n25: number }
interface Out25 { v25: number }
interface In26 { n26: number }
interface Out26 { v26: number }
interface In27 { n27: number }
interface Out27 { v27: number }
interface In28 { n28: number }
interface Out28 { v28: number }
interface In29 { n29: number }
interface Out29 { v29: number }
interface In30 { n30: number }
interface Out30 { v30: number }
interface In31 { n31: number }
interface Out31 { v31: number }
interface In32 { n32: number }
interface Out32 { v32: number }
interface In33 { n33: number }
interface Out33 { v33: number }
interface In34 { n34: number }
interface Out34 { v34: number }
interface In35 { n35: number }
interface Out35 { v35: number }
interface In36 { n36: number }
interface Out36 { v36: number }
interface In37 { n37: number }
interface Out37 { v37: number }
interface In38 { n38: number }
interface Out38 { v38: number }
interface In39 { n39: number }
interface Out39 { v39: number }
interface In40 { n40: number }
interface Out40 { v40: number }
interface In41 { n41: number }
interface Out41 { v41: number }
interface In42 { n42: number }
interface Out42 { v42: number }
interface In43 { n43: number }
interface Out43 { v43: number }
interface In44 { n44: number }
interface Out44 { v44: number }
interface In45 { n45: number }
interface Out45 { v45: number }
interface In46 { n46: number }
interface Out46 { v46: number }
interface In47 { n47: number }
interface Out47 { v47: number }
interface In48 { n48: number }
interface Out48 { v48: number }
interface In49 { n49: number }
interface Out49 { v49: number }
interface In50 { n50: number }
interface Out50 { v50: number }
interface In51 { n51: number }
interface Out51 { v51: number }
interface In52 { n52: number }
interface Out52 { v52: number }
interface In53 { n53: number }
interface Out53 { v53: number }
interface In54 { n54: number }
interface Out54 { v54: number }
interface In55 { n55: number }
interface Out55 { v55: number }
interface In56 { n56: number }
interface Out56 { v56: number }
interface In57 { n57: number }
interface Out57 { v57: number }
interface In58 { n58: number }
interface Out58 { v58: number }
interface In59 { n59: number }
interface Out59 { v59: number }
interface In60 { n60: number }
interface Out60 { v60: number }
interface In61 { n61: number }
interface Out61 { v61: number }
interface In62 { n62: number }
interface Out62 { v62: number }
interface In63 { n63: number }
interface Out63 { v63: number }
interface In64 { n64: number }
interface Out64 { v64: number }
interface In65 { n65: number }
interface Out65 { v65: number }
interface In66 { n66: number }
interface Out66 { v66: number }
interface In67 { n67: number }
interface Out67 { v67: number }
interface In68 { n68: number }
interface Out68 { v68: number }
interface In69 { n69: number }
interface Out69 { v69: number }
interface In70 { n70: number }
interface Out70 { v70: number }
interface In71 { n71: number }
interface Out71 { v71: number }
interface In72 { n72: number }
interface Out72 { v72: number }
interface In73 { n73: number }
interface Out73 { v73: number }
interface In74 { n74: number }
interface Out74 { v74: number }
interface In75 { n75: number }
interface Out75 { v75: number }
interface In76 { n76: number }
interface Out76 { v76: number }
interface In77 { n77: number }
interface Out77 { v77: number }
interface In78 { n78: number }
interface Out78 { v78: number }
interface In79 { n79: number }
interface Out79 { v79: number }
interface In80 { n80: number }
interface Out80 { v80: number }
interface In81 { n81: number }
interface Out81 { v81: number }
interface In82 { n82: number }
interface Out82 { v82: number }
interface In83 { n83: number }
interface Out83 { v83: number }
interface In84 { n84: number }
interface Out84 { v84: number }
interface In85 { n85: number }
interface Out85 { v85: number }
interface In86 { n86: number }
interface Out86 { v86: number }
interface In87 { n87: number }
interface Out87 { v87: number }
interface In88 { n88: number }
interface Out88 { v88: number }
interface In89 { n89: number }
interface Out89 { v89: number }
interface In90 { n90: number }
interface Out90 { v90: number }
interface In91 { n91: number }
interface Out91 { v91: number }
interface In92 { n92: number }
interface Out92 { v92: number }
interface In93 { n93: number }
interface Out93 { v93: number }
interface In94 { n94: number }
interface Out94 { v94: number }
interface In95 { n95: number }
interface Out95 { v95: number }
interface In96 { n96: number }
interface Out96 { v96: number }
interface In97 { n97: number }
interface Out97 { v97: number }
interface In98 { n98: number }
interface Out98 { v98: number }
interface In99 { n99: number }
interface Out99 { v99: number }

export function main(): void {
  let total = 0
  total += run<In0, Out0>({ n0: 0 }, (x) => ({ v0: x.n0 * 2 })).get().v0
  total += run<In1, Out1>({ n1: 1 }, (x) => ({ v1: x.n1 * 2 })).get().v1
  total += run<In2, Out2>({ n2: 2 }, (x) => ({ v2: x.n2 * 2 })).get().v2
  total += run<In3, Out3>({ n3: 3 }, (x) => ({ v3: x.n3 * 2 })).get().v3
  total += run<In4, Out4>({ n4: 4 }, (x) => ({ v4: x.n4 * 2 })).get().v4
  total += run<In5, Out5>({ n5: 5 }, (x) => ({ v5: x.n5 * 2 })).get().v5
  total += run<In6, Out6>({ n6: 6 }, (x) => ({ v6: x.n6 * 2 })).get().v6
  total += run<In7, Out7>({ n7: 7 }, (x) => ({ v7: x.n7 * 2 })).get().v7
  total += run<In8, Out8>({ n8: 8 }, (x) => ({ v8: x.n8 * 2 })).get().v8
  total += run<In9, Out9>({ n9: 9 }, (x) => ({ v9: x.n9 * 2 })).get().v9
  total += run<In10, Out10>({ n10: 10 }, (x) => ({ v10: x.n10 * 2 })).get().v10
  total += run<In11, Out11>({ n11: 11 }, (x) => ({ v11: x.n11 * 2 })).get().v11
  total += run<In12, Out12>({ n12: 12 }, (x) => ({ v12: x.n12 * 2 })).get().v12
  total += run<In13, Out13>({ n13: 13 }, (x) => ({ v13: x.n13 * 2 })).get().v13
  total += run<In14, Out14>({ n14: 14 }, (x) => ({ v14: x.n14 * 2 })).get().v14
  total += run<In15, Out15>({ n15: 15 }, (x) => ({ v15: x.n15 * 2 })).get().v15
  total += run<In16, Out16>({ n16: 16 }, (x) => ({ v16: x.n16 * 2 })).get().v16
  total += run<In17, Out17>({ n17: 17 }, (x) => ({ v17: x.n17 * 2 })).get().v17
  total += run<In18, Out18>({ n18: 18 }, (x) => ({ v18: x.n18 * 2 })).get().v18
  total += run<In19, Out19>({ n19: 19 }, (x) => ({ v19: x.n19 * 2 })).get().v19
  total += run<In20, Out20>({ n20: 20 }, (x) => ({ v20: x.n20 * 2 })).get().v20
  total += run<In21, Out21>({ n21: 21 }, (x) => ({ v21: x.n21 * 2 })).get().v21
  total += run<In22, Out22>({ n22: 22 }, (x) => ({ v22: x.n22 * 2 })).get().v22
  total += run<In23, Out23>({ n23: 23 }, (x) => ({ v23: x.n23 * 2 })).get().v23
  total += run<In24, Out24>({ n24: 24 }, (x) => ({ v24: x.n24 * 2 })).get().v24
  total += run<In25, Out25>({ n25: 25 }, (x) => ({ v25: x.n25 * 2 })).get().v25
  total += run<In26, Out26>({ n26: 26 }, (x) => ({ v26: x.n26 * 2 })).get().v26
  total += run<In27, Out27>({ n27: 27 }, (x) => ({ v27: x.n27 * 2 })).get().v27
  total += run<In28, Out28>({ n28: 28 }, (x) => ({ v28: x.n28 * 2 })).get().v28
  total += run<In29, Out29>({ n29: 29 }, (x) => ({ v29: x.n29 * 2 })).get().v29
  total += run<In30, Out30>({ n30: 30 }, (x) => ({ v30: x.n30 * 2 })).get().v30
  total += run<In31, Out31>({ n31: 31 }, (x) => ({ v31: x.n31 * 2 })).get().v31
  total += run<In32, Out32>({ n32: 32 }, (x) => ({ v32: x.n32 * 2 })).get().v32
  total += run<In33, Out33>({ n33: 33 }, (x) => ({ v33: x.n33 * 2 })).get().v33
  total += run<In34, Out34>({ n34: 34 }, (x) => ({ v34: x.n34 * 2 })).get().v34
  total += run<In35, Out35>({ n35: 35 }, (x) => ({ v35: x.n35 * 2 })).get().v35
  total += run<In36, Out36>({ n36: 36 }, (x) => ({ v36: x.n36 * 2 })).get().v36
  total += run<In37, Out37>({ n37: 37 }, (x) => ({ v37: x.n37 * 2 })).get().v37
  total += run<In38, Out38>({ n38: 38 }, (x) => ({ v38: x.n38 * 2 })).get().v38
  total += run<In39, Out39>({ n39: 39 }, (x) => ({ v39: x.n39 * 2 })).get().v39
  total += run<In40, Out40>({ n40: 40 }, (x) => ({ v40: x.n40 * 2 })).get().v40
  total += run<In41, Out41>({ n41: 41 }, (x) => ({ v41: x.n41 * 2 })).get().v41
  total += run<In42, Out42>({ n42: 42 }, (x) => ({ v42: x.n42 * 2 })).get().v42
  total += run<In43, Out43>({ n43: 43 }, (x) => ({ v43: x.n43 * 2 })).get().v43
  total += run<In44, Out44>({ n44: 44 }, (x) => ({ v44: x.n44 * 2 })).get().v44
  total += run<In45, Out45>({ n45: 45 }, (x) => ({ v45: x.n45 * 2 })).get().v45
  total += run<In46, Out46>({ n46: 46 }, (x) => ({ v46: x.n46 * 2 })).get().v46
  total += run<In47, Out47>({ n47: 47 }, (x) => ({ v47: x.n47 * 2 })).get().v47
  total += run<In48, Out48>({ n48: 48 }, (x) => ({ v48: x.n48 * 2 })).get().v48
  total += run<In49, Out49>({ n49: 49 }, (x) => ({ v49: x.n49 * 2 })).get().v49
  total += run<In50, Out50>({ n50: 50 }, (x) => ({ v50: x.n50 * 2 })).get().v50
  total += run<In51, Out51>({ n51: 51 }, (x) => ({ v51: x.n51 * 2 })).get().v51
  total += run<In52, Out52>({ n52: 52 }, (x) => ({ v52: x.n52 * 2 })).get().v52
  total += run<In53, Out53>({ n53: 53 }, (x) => ({ v53: x.n53 * 2 })).get().v53
  total += run<In54, Out54>({ n54: 54 }, (x) => ({ v54: x.n54 * 2 })).get().v54
  total += run<In55, Out55>({ n55: 55 }, (x) => ({ v55: x.n55 * 2 })).get().v55
  total += run<In56, Out56>({ n56: 56 }, (x) => ({ v56: x.n56 * 2 })).get().v56
  total += run<In57, Out57>({ n57: 57 }, (x) => ({ v57: x.n57 * 2 })).get().v57
  total += run<In58, Out58>({ n58: 58 }, (x) => ({ v58: x.n58 * 2 })).get().v58
  total += run<In59, Out59>({ n59: 59 }, (x) => ({ v59: x.n59 * 2 })).get().v59
  total += run<In60, Out60>({ n60: 60 }, (x) => ({ v60: x.n60 * 2 })).get().v60
  total += run<In61, Out61>({ n61: 61 }, (x) => ({ v61: x.n61 * 2 })).get().v61
  total += run<In62, Out62>({ n62: 62 }, (x) => ({ v62: x.n62 * 2 })).get().v62
  total += run<In63, Out63>({ n63: 63 }, (x) => ({ v63: x.n63 * 2 })).get().v63
  total += run<In64, Out64>({ n64: 64 }, (x) => ({ v64: x.n64 * 2 })).get().v64
  total += run<In65, Out65>({ n65: 65 }, (x) => ({ v65: x.n65 * 2 })).get().v65
  total += run<In66, Out66>({ n66: 66 }, (x) => ({ v66: x.n66 * 2 })).get().v66
  total += run<In67, Out67>({ n67: 67 }, (x) => ({ v67: x.n67 * 2 })).get().v67
  total += run<In68, Out68>({ n68: 68 }, (x) => ({ v68: x.n68 * 2 })).get().v68
  total += run<In69, Out69>({ n69: 69 }, (x) => ({ v69: x.n69 * 2 })).get().v69
  total += run<In70, Out70>({ n70: 70 }, (x) => ({ v70: x.n70 * 2 })).get().v70
  total += run<In71, Out71>({ n71: 71 }, (x) => ({ v71: x.n71 * 2 })).get().v71
  total += run<In72, Out72>({ n72: 72 }, (x) => ({ v72: x.n72 * 2 })).get().v72
  total += run<In73, Out73>({ n73: 73 }, (x) => ({ v73: x.n73 * 2 })).get().v73
  total += run<In74, Out74>({ n74: 74 }, (x) => ({ v74: x.n74 * 2 })).get().v74
  total += run<In75, Out75>({ n75: 75 }, (x) => ({ v75: x.n75 * 2 })).get().v75
  total += run<In76, Out76>({ n76: 76 }, (x) => ({ v76: x.n76 * 2 })).get().v76
  total += run<In77, Out77>({ n77: 77 }, (x) => ({ v77: x.n77 * 2 })).get().v77
  total += run<In78, Out78>({ n78: 78 }, (x) => ({ v78: x.n78 * 2 })).get().v78
  total += run<In79, Out79>({ n79: 79 }, (x) => ({ v79: x.n79 * 2 })).get().v79
  total += run<In80, Out80>({ n80: 80 }, (x) => ({ v80: x.n80 * 2 })).get().v80
  total += run<In81, Out81>({ n81: 81 }, (x) => ({ v81: x.n81 * 2 })).get().v81
  total += run<In82, Out82>({ n82: 82 }, (x) => ({ v82: x.n82 * 2 })).get().v82
  total += run<In83, Out83>({ n83: 83 }, (x) => ({ v83: x.n83 * 2 })).get().v83
  total += run<In84, Out84>({ n84: 84 }, (x) => ({ v84: x.n84 * 2 })).get().v84
  total += run<In85, Out85>({ n85: 85 }, (x) => ({ v85: x.n85 * 2 })).get().v85
  total += run<In86, Out86>({ n86: 86 }, (x) => ({ v86: x.n86 * 2 })).get().v86
  total += run<In87, Out87>({ n87: 87 }, (x) => ({ v87: x.n87 * 2 })).get().v87
  total += run<In88, Out88>({ n88: 88 }, (x) => ({ v88: x.n88 * 2 })).get().v88
  total += run<In89, Out89>({ n89: 89 }, (x) => ({ v89: x.n89 * 2 })).get().v89
  total += run<In90, Out90>({ n90: 90 }, (x) => ({ v90: x.n90 * 2 })).get().v90
  total += run<In91, Out91>({ n91: 91 }, (x) => ({ v91: x.n91 * 2 })).get().v91
  total += run<In92, Out92>({ n92: 92 }, (x) => ({ v92: x.n92 * 2 })).get().v92
  total += run<In93, Out93>({ n93: 93 }, (x) => ({ v93: x.n93 * 2 })).get().v93
  total += run<In94, Out94>({ n94: 94 }, (x) => ({ v94: x.n94 * 2 })).get().v94
  total += run<In95, Out95>({ n95: 95 }, (x) => ({ v95: x.n95 * 2 })).get().v95
  total += run<In96, Out96>({ n96: 96 }, (x) => ({ v96: x.n96 * 2 })).get().v96
  total += run<In97, Out97>({ n97: 97 }, (x) => ({ v97: x.n97 * 2 })).get().v97
  total += run<In98, Out98>({ n98: 98 }, (x) => ({ v98: x.n98 * 2 })).get().v98
  total += run<In99, Out99>({ n99: 99 }, (x) => ({ v99: x.n99 * 2 })).get().v99
  console.log(total)
}
