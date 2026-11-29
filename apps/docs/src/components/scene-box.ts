const edgeVertices = [
  0, 1, 1, 3, 3, 2, 2, 0,
  4, 5, 5, 7, 7, 6, 6, 4,
  0, 4, 1, 5, 2, 6, 3, 7,
];
const faceVertices = [
  0, 1, 3, 0, 3, 2, 4, 6, 7, 4, 7, 5,
  0, 4, 5, 0, 5, 1, 2, 3, 7, 2, 7, 6,
  0, 2, 6, 0, 6, 4, 1, 5, 7, 1, 7, 3,
];

export function boxVertices(shape: 'edges' | 'faces', width: number, height = width, depth = width) {
  const corners = [
    [-width, -height, -depth], [width, -height, -depth],
    [-width, height, -depth], [width, height, -depth],
    [-width, -height, depth], [width, -height, depth],
    [-width, height, depth], [width, height, depth],
  ];
  const indices = shape === 'edges' ? edgeVertices : faceVertices;
  return new Float32Array(indices.flatMap(index => corners[index]));
}
